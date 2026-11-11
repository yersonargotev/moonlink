# GitHub conversations on issues and pull requests

Research for showing (and possibly writing) comments, reviews and review threads in MoonLink.
Gathered 2026-11-10. Sources:

- **Schema**: live introspection of `api.github.com/graphql` via `gh api graphql` (read-only `__type` / `__schema` queries). Cited as *schema: `Type.field`*.
- **Live probe**: read-only queries against `cli/cli` PR #14963 (155 issue comments, 5 reviews, 1 review thread, 177 timeline items). Cited as *probe*.
- **cli/cli** at commit `18374541e44a` (2026-11-10). Paths are relative to https://github.com/cli/cli/blob/trunk/.
- **go-gh** `v2.17.0` (the version MoonLink and cli/cli both pin): `pkg/markdown/markdown.go`.
- **gh-dash** at commit `e6752f8f2cf1` (2026-10-26). Paths are relative to https://github.com/dlvhdr/gh-dash/blob/main/.
- **docs.github.com** pages linked inline.

## 1. Entity model

### 1.1 Three kinds of "comment" on a PR, one on an issue

| Kind | GraphQL type | Where it lives | Exists on |
| --- | --- | --- | --- |
| Conversation comment | `IssueComment` | `Issue.comments`, `PullRequest.comments` | issues and PRs |
| Review (summary body + verdict) | `PullRequestReview` | `PullRequest.reviews` | PRs |
| Inline diff comment | `PullRequestReviewComment` | `PullRequestReviewThread.comments`, `PullRequestReview.comments` | PRs |

A PR's "Conversation" tab therefore mixes three collections. `Issue.comments` and `PullRequest.comments` are both `IssueComment` connections (schema: `Issue.comments`, `PullRequest.comments`). REST says the same: review comments "are comments made on a portion of the unified diff during a pull request review" and "are different from commit comments and issue comments in a pull request" (https://docs.github.com/en/rest/pulls/comments).

Shared interfaces (schema, `possibleTypes`):

- `Comment`: `IssueComment`, `PullRequestReview`, `PullRequestReviewComment` (also `Issue`, `PullRequest`, and others).
- `Minimizable`: `IssueComment`, `PullRequestReview`, `PullRequestReviewComment` (not `Issue` or `PullRequest`).
- `Reactable`, `Updatable`, `Deletable`: all three comment kinds. `Reactable` and `Updatable` also cover `Issue` and `PullRequest`.

### 1.2 Fields common to all three comment kinds

These are on `IssueComment`, `PullRequestReview` and `PullRequestReviewComment` (schema):

- `id` (node ID, used by every mutation), `url`, `resourcePath`, `fullDatabaseId`. `databaseId` is deprecated on reviews and review comments ("does not support 64-bit … Use `fullDatabaseId`").
- `author: Actor` (nullable, because deleted users become ghosts), `editor: Actor`.
- `authorAssociation: CommentAuthorAssociation`, one of `MEMBER, OWNER, MANNEQUIN, COLLABORATOR, CONTRIBUTOR, FIRST_TIME_CONTRIBUTOR, FIRST_TIMER, NONE`.
- `body` ("The body as Markdown"), `bodyText` ("rendered to text"), `bodyHTML` ("rendered to HTML"). See §4.
- `createdAt`, `publishedAt`, `updatedAt`, `lastEditedAt` ("The moment the editor made the last edit"), `includesCreatedEdit` ("Check if this comment was edited and includes an edit with the creation data"), `userContentEdits` (edit history connection), `createdViaEmail`.
- `isMinimized`, `minimizedReason`. The reason is "One of `abuse`, `off-topic`, `outdated`, `resolved`, `duplicate`, `spam`, and `low-quality`. Note that the case and formatting of these values differs from the inputs to the `MinimizeComment` mutation" (schema: `IssueComment.minimizedReason`). The mutation input enum is `ReportedContentClassifiers`: `SPAM, ABUSE, OFF_TOPIC, OUTDATED, DUPLICATE, RESOLVED, LOW_QUALITY`. Observed live (2026-11-10, `cli/cli#9569`, `#14963`): GitHub also returns some reasons in the input enum's form, `SPAM` and `LOW_QUALITY`, beside lowercase `spam`; MoonLink lowercases them and turns `_` into `-`.
- `reactionGroups: [ReactionGroup]`, `reactions` (connection).
- Viewer permissions: `viewerCanUpdate`, `viewerCanDelete`, `viewerCanReact`, `viewerCanMinimize`, `viewerCanUnminimize`, `viewerCannotUpdateReasons`, `viewerDidAuthor`.

Only on `IssueComment`: `isPinned`, `pinnedAt`, `pinnedBy`, `viewerCanPin`, `viewerCanUnpin`, `issue`, `pullRequest` (schema: `IssueComment`).

### 1.3 PullRequestReview

- `state: PullRequestReviewState`, one of `PENDING, COMMENTED, APPROVED, CHANGES_REQUESTED, DISMISSED` (schema).
- `body` is the review's top-level summary and may be empty. `submittedAt` is null while the review is `PENDING`.
- `comments` (`PullRequestReviewCommentConnection`): the inline comments submitted *with this review*. `commit`, `onBehalfOf` (teams), `authorCanPushToRepository`, `isCopilotCodeReview`, `copilotCodeReviewEffort` (schema: `PullRequestReview`).
- Each reply in a review thread is its own review. In the probe, both replies in the single thread belonged to distinct `PullRequestReview`s with `state: COMMENTED`. Two of the PR's five reviews had an empty body and one comment each. Listing `reviews` naively therefore produces empty "commented" entries, which is why gh filters them (§2.4).
- Related connections on `PullRequest`: `latestReviews` ("latest reviews per user … that are not also pending review") and `latestOpinionatedReviews(writersOnly:)` (schema).

### 1.4 PullRequestReviewThread

Schema: `PullRequestReviewThread`:

- `isResolved`, `resolvedBy: User`, `isCollapsed` ("Whether or not the thread has been collapsed (resolved)"), `isOutdated` ("outdated by newer changes").
- `path`, `line`, `startLine` (multi-line only), `originalLine`, `originalStartLine`, `diffSide: DiffSide` (`LEFT`/`RIGHT`), `startDiffSide`.
- `subjectType: PullRequestReviewThreadSubjectType`, either `LINE` or `FILE` (file-level comments have no line).
- `comments(first, last, after, before, skip)`. This is the only connection in this area that accepts `skip`.
- `viewerCanReply`, `viewerCanResolve`, `viewerCanUnresolve`.
- The thread has no author or timestamps of its own (none in the schema). Read them from its first comment.

In the probe, a resolved thread returned `isResolved: true, isCollapsed: true, path: "go.mod", line: 51, startLine: 51, diffSide: RIGHT, subjectType: LINE`.

### 1.5 PullRequestReviewComment and replies

Schema: `PullRequestReviewComment`:

- `path`, `line`, `startLine`, `originalLine`, `originalStartLine`, `diffHunk` ("The diff hunk to which the comment applies"), `commit`, `originalCommit`, `outdated`, `subjectType`.
- `state: PullRequestReviewCommentState`, either `PENDING` (part of a pending review) or `SUBMITTED`. `draftedAt`.
- `pullRequestReview` (the owning review) and `replyTo: PullRequestReviewComment`.
- Deprecated: `position` and `originalPosition` ("phasing out diff-relative positioning … Use the `line` and `startLine` fields").

**Threading is flat.** REST: "This must be the ID of a top-level review comment, not a reply to that comment. Replies to replies are not supported" (https://docs.github.com/en/rest/pulls/comments). In the probe, both replies' `replyTo.id` pointed at the thread's first comment. A thread is a root comment plus a flat list of replies, ordered by the thread's `comments` connection. Nesting by `replyTo` gains nothing.

### 1.6 Reactions

`ReactionGroup` has `content`, `createdAt`, `reactors` (connection), `subject` and `viewerHasReacted`. `users` is deprecated: "Reactors can now be mannequins, bots, and organizations. Use the `reactors` field instead. Removal on 2021-10-01 UTC". It is still served (schema). `ReactionContent` is one of `THUMBS_UP, THUMBS_DOWN, LAUGH, HOORAY, CONFUSED, HEART, ROCKET, EYES`. gh still selects `reactionGroups{content,users{totalCount}}` (`api/query_builder.go`). The non-deprecated equivalent is `reactors{totalCount}`.

### 1.7 Timeline

`Issue.timelineItems` and `PullRequest.timelineItems` take `(since: DateTime, skip: Int, itemTypes: [...], first/last/after/before)`. The old `timeline` field is deprecated (schema).

- `IssueTimelineItems` union (50 members) includes `IssueComment`, `CrossReferencedEvent`, `ReferencedEvent`, `MentionedEvent`, `LabeledEvent`/`UnlabeledEvent`, `AssignedEvent`/`UnassignedEvent`, `ClosedEvent`/`ReopenedEvent`, `RenamedTitleEvent`, `MilestonedEvent`/`DemilestonedEvent`, `LockedEvent`, `TransferredEvent`, `MarkedAsDuplicateEvent`, `ConnectedEvent`, `SubIssueAddedEvent`/`SubIssueRemovedEvent`, `ParentIssueAddedEvent`, `BlockedByAddedEvent`, `IssueTypeChangedEvent`, `IssueFieldChangedEvent`, `AddedToProjectV2Event`, `ProjectV2ItemStatusChangedEvent`, `CommentDeletedEvent`, `IssueCommentPinnedEvent` and others (schema).
- `PullRequestTimelineItems` adds `PullRequestCommit`, `PullRequestCommitCommentThread`, `PullRequestReview`, `PullRequestReviewThread`, `PullRequestRevisionMarker`, `MergedEvent`, `ReviewRequestedEvent`, `ReviewRequestRemovedEvent`, `ReviewDismissedEvent`, `ReadyForReviewEvent`, `ConvertToDraftEvent`, `HeadRefForcePushedEvent`, `BaseRefChangedEvent`, `AutoMergeEnabledEvent`, `AddedToMergeQueueEvent`, `DeployedEvent` and others (schema).
- The connection exposes `totalCount`, `filteredCount` ("after applying `before` and `after` filters"), `pageCount` and `updatedAt` (schema: `PullRequestTimelineItemsConnection`). `totalCount` ignores `itemTypes`. In the probe, `itemTypes:[ISSUE_COMMENT,PULL_REQUEST_REVIEW]` still returned `totalCount: 177` with `filteredCount: 158`, and `itemTypes:[PULL_REQUEST_REVIEW]` returned `filteredCount: 3`. Use `filteredCount` for "N items" with a filter.
- The PR's inline threads appear in the timeline under their `PullRequestReview` node (probe: the type histogram for the first 100 items had `PullRequestReview` but no `PullRequestReviewThread`). Fetch `PullRequestReview.comments` or `PullRequest.reviewThreads` to get the inline content.
- In the probe, `first: 250` returned 169 nodes against a `totalCount` of 177, so some counted items do not come back as nodes. Do not loop until `len == totalCount`; loop on `pageInfo.hasNextPage`.

REST equivalent: `GET /repos/{owner}/{repo}/issues/{issue_number}/timeline`, with `per_page` defaulting to 30 and capped at 100 (https://docs.github.com/en/rest/issues/timeline). Event types are listed at https://docs.github.com/en/rest/using-the-rest-api/issue-event-types.

## 2. Fetching a conversation

### 2.1 Connection limits (verified live)

- Docs: "Values of `first` and `last` must be within 1-100", and a call may not request more than 500,000 total nodes (https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api).
- Probe: `comments(first:101)` and `reviewThreads(first:101)` fail with `EXCESSIVE_PAGINATION` ("exceeds the `first` limit of 100 records"). **`timelineItems` is the exception.** `first: 250` succeeds, and `first: 251` fails with "exceeds the `first` limit of 250 records". The docs do not mention this, so treat it as observed behaviour.
- `comments(orderBy:)` accepts `IssueCommentOrder` with field `UPDATED_AT` only (schema: `IssueCommentOrderField`). Without `orderBy`, the probe returned comments in ascending `createdAt` order.

### 2.2 Strategies

**A. Separate connections (what gh does).**
- Issue: `comments(first:100)`, paginated.
- PR: `comments(first:100)`, `reviews(first:100)`, optionally `reviewThreads(first:100){ comments(first:N) }`.

Merge the results client-side by timestamp. The cost is small (§2.3) and each collection has a stable type. You lose non-comment events.

**B. `timelineItems` with `itemTypes`.**
- Issue: `[ISSUE_COMMENT, CROSS_REFERENCED_EVENT, LABELED_EVENT, …]`.
- PR: additionally `PULL_REQUEST_REVIEW`, `MERGED_EVENT`, `REVIEW_REQUESTED_EVENT`, `PULL_REQUEST_COMMIT`.

This gives server-ordered chronology with events in one connection, up to 250 per page. Each union member needs its own inline fragment. Inline review comments still need nested `...on PullRequestReview { comments(first:N) }` or a separate `reviewThreads` query.

**C. Review threads for a "Files/Threads" view.** Use `reviewThreads(first:100){ nodes{ isResolved isOutdated path line startLine diffSide subjectType comments(first:K){ totalCount nodes{...} } } }`. Paginate the inner `comments` per thread with `node(id: threadId) { ...on PullRequestReviewThread { comments(after:) } }` when `totalCount > K`. This is the only view that keeps resolved/outdated state and file/line anchoring.

Nested pagination is per parent. Each inner connection has its own cursor, so refetch the parent by `node(id:)` (the pattern gh uses in `pkg/cmd/issue/view/http.go` and `pkg/cmd/pr/shared/finder.go`).

### 2.3 Rate-limit cost

Docs formula: add up the requests each connection needs, assuming every one hits its `first`/`last` limit, then divide by 100 and round. Minimum 1. Users get 5,000 points/hour (rate-limits page above).

Probe results with `rateLimit(dryRun:true){cost}` or `rateLimit{cost}`:

| Query | Cost |
| --- | --- |
| `issue.comments(first:100)` | 1 |
| `pullRequest.timelineItems(first:100)` or `(first:250)` | 1 |
| `comments(100)` + `reviews(100)` + `reviewThreads(100){comments(50){reactionGroups}}` | 1 |
| `reviewThreads(100){comments(100)}` | 1 (1 + 100 requests = 101 → 1) |
| `reviews(100){comments(100)}` + `reviewThreads(100){comments(100)}` | 2 |
| `timelineItems(100){ ...on PullRequestReview{comments(100)} ...on PullRequestReviewThread{comments(100)} }` | 1 |

**Conclusion:** a full single-PR conversation costs about 1–2 points per page. Point cost is not the constraint.

Other limits from the same docs page:
- Requests over 10 seconds are terminated, and timeouts deduct extra points.
- Secondary limits: mutations weigh 5 points versus 1 for queries. Content creation is capped at "no more than 80 content-generating requests per minute and no more than 500 … per hour", and GitHub advises pausing about 1 second between mutations.

### 2.4 How `gh issue view --comments` works

- Without `--comments`, the default fields include the pseudo-field `lastComment`, which expands to `comments(last: 1){…, totalCount}` (`pkg/cmd/issue/view/view.go`, `api/query_builder.go` `issueCommentLast`). The preview shows the newest comment plus "Not showing N comments" and "Use --comments to view the full conversation" (`pkg/cmd/pr/shared/comments.go` `CommentList`).
- With `--comments`, gh swaps `lastComment` for `comments`. That selects `comments(first: 100){ nodes{ id, author{login,...on User{id,name}}, authorAssociation, body, createdAt, includesCreatedEdit, isMinimized, minimizedReason, reactionGroups{content,users{totalCount}}, url, viewerDidAuthor }, pageInfo{hasNextPage,endCursor}, totalCount }` (`api/query_builder.go` `issueComments`).
- `preloadIssueComments` then loops `node(id:){ ...on Issue{ comments(first:100, after:$endCursor) } }` until `hasNextPage` is false (`pkg/cmd/issue/view/http.go`). **All comments are fetched**, with no cap. Events are not fetched.

### 2.5 How `gh pr view --comments` works

- `defaultFields` always includes `comments` and `reviews` (`pkg/cmd/pr/view/view.go`). gh fetches all of both even without `--comments`. `preloadPrReviews` and `preloadPrComments` run concurrently in an errgroup and paginate by 100 (`pkg/cmd/pr/shared/finder.go`).
- The review selection is `reviews(first:100){ nodes{ id, author{login}, authorAssociation, submittedAt, body, state, commit{oid}, reactionGroups{…} } … }` (`api/query_builder.go` `prReviews`). **Inline review comments and review threads are never fetched.** gh shows only review summaries.
- `DisplayableReviews()` drops `PENDING` reviews and `COMMENTED` reviews with an empty body (`api/queries_pr_review.go`). That removes the per-reply empty reviews described in §1.3.
- `sortComments` puts comments and reviews behind a shared `Comment` interface (`Identifier, AuthorLogin, Association, Content, Created, HiddenReason, IsEdited, IsHidden, Link, Reactions, Status`) and sorts by `Created()`. For a review, `Created()` is `submittedAt` (`pkg/cmd/pr/shared/comments.go`, `api/queries_pr_review.go`).
- Rendering (`formatComment`):
  - **Header:** bold author, then the review state ("approved" green / "requested changes" red / "commented"; `DISMISSED` displays as "commented"), then ` (Association)` unless `NONE`, then ` • <fuzzy ago>`, then ` • Edited` if `includesCreatedEdit`, and ` • Newest comment` on the last item.
  - **Reactions:** one line of reaction counts.
  - **Body:** markdown rendered with `markdown.Render`, or "No body provided".
  - **Footer:** `View the full review: <url>` whenever `Link()` is non-empty.
  - **Minimized comments:** only `<author> • This comment has been marked as <reason>`.
- Raw (non-TTY) output: `RawCommentList` prints `author:`, `association:`, `edited:`, `status:` and then the body between `--` lines. Minimized comments are skipped entirely (`formatRawComment`).
- gh's own reviewer list (`prReviewerList`) is built from `reviews` plus `reviewRequests`, keeping the last state per non-author reviewer (`pkg/cmd/pr/view/view.go`).

## 3. Mutations and permissions

All of the following exist and are **not** marked deprecated at the field level (schema: `__schema.mutationType`):

| Mutation | Input (required marked `!`) | Purpose |
| --- | --- | --- |
| `addComment` | `subjectId: ID!, body: String!` | Comment on an issue or PR (MoonLink already has this: `internal/github/github.go` `AddComment`) |
| `updateIssueComment` | `id: ID!, body: String!` | Edit an issue/PR comment |
| `deleteIssueComment` | `id: ID!` | Delete one |
| `addPullRequestReview` | `pullRequestId: ID!, commitOID, body, event: PullRequestReviewEvent, threads: [DraftPullRequestReviewThread]`, plus `comments` (deprecated, see below) | Create a review. It stays pending without `event`, or is submitted immediately with `event` |
| `submitPullRequestReview` | `pullRequestReviewId` or `pullRequestId`, `event: PullRequestReviewEvent!`, `body` | Submit a pending review |
| `addPullRequestReviewThread` | `body: String!, path, line, side, startLine, startSide, subjectType`, `pullRequestId` or `pullRequestReviewId` | New inline thread |
| `addPullRequestReviewThreadReply` | `pullRequestReviewThreadId: ID!, body: String!`, optional `pullRequestReviewId` | Reply to a thread |
| `addPullRequestReviewComment` | `pullRequestId, pullRequestReviewId, commitOID, body, path, position, inReplyTo` | **Being deprecated.** Every input field carries "Upcoming Change on 2023-10-01 UTC … use addPullRequestReviewThread or addPullRequestReviewThreadReply instead. Reason: We are deprecating the addPullRequestReviewComment mutation" (schema: `AddPullRequestReviewCommentInput`) |
| `updatePullRequestReview`, `deletePullRequestReview`, `dismissPullRequestReview` | — | Review body edit, delete pending, dismiss |
| `updatePullRequestReviewComment`, `deletePullRequestReviewComment` | — | Inline comment edit/delete |
| `resolveReviewThread` / `unresolveReviewThread` | `threadId: ID!`; resolve also takes `resolutionReason: ADDRESSED / WONT_FIX / INVALID` | Thread resolution |
| `addReaction` / `removeReaction` | `subjectId: ID!, content: ReactionContent!` | Reactions on any `Reactable` |
| `minimizeComment` / `unminimizeComment` | `subjectId: ID!, classifier: ReportedContentClassifiers!` | Hide a comment |
| `pinIssueComment` / `unpinIssueComment` | — | Pin an issue comment |

Notes:

- `PullRequestReviewEvent` is one of `COMMENT, APPROVE, REQUEST_CHANGES, DISMISS` (schema).
- `AddPullRequestReviewInput.comments` (`DraftPullRequestReviewComment{path, position, body}`) is flagged "`comments` will be removed. use the `threads` argument instead. Reason: We are deprecating comment fields that use diff-relative positioning" (schema). Use `threads` with `DraftPullRequestReviewThread{path, line, side, startLine, startSide, body}`.
- `gh pr review` only calls `addPullRequestReview` with `event` (APPROVE / REQUEST_CHANGES / COMMENT) and `body`, with no threads (`api/queries_pr_review.go` `AddReview`). gh's issue comment edit/delete goes through `updateIssueComment` / `deleteIssueComment` (`api/queries_comments.go`).
- Before writing, use the schema's `viewerCan*` booleans to decide whether to offer an action: `viewerCanUpdate`, `viewerCanDelete`, `viewerCanReact`, `viewerCanMinimize`, and on threads `viewerCanReply`, `viewerCanResolve`, `viewerCanUnresolve`.

### 3.1 Scopes

- **Classic OAuth / PAT:** `repo` "Grants full access to public and private repositories", and `public_repo` is limited to public repos. With no scope at all, the token gets read-only public information (https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps). Reading conversations on private repos and writing any comment, review, reaction or resolution therefore falls under `repo`.
- **gh defaults:** `gh auth login` requests minimum scopes `repo`, `read:org`, `gist` (`internal/authflow/flow.go`), and `pkg/cmd/auth/shared/login_flow.go` lists `repo`, `read:org` as the minimum for pasted tokens. **MoonLink's `RequiredScopes` already include `repo`** (`internal/gh/gh.go`). No new classic scope is needed for anything in this document.
- **Fine-grained PATs** (https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens; REST rows, the GraphQL equivalents need the same permissions):
  - Issue comments (create, update, delete), including on PRs: **Issues: write *or* Pull requests: write**.
  - Timeline: Issues: read *or* Pull requests: read.
  - Issue comment reactions: Issues: write.
  - Review comment reactions: Pull requests: write.
  - Review comments, replies (`…/comments/{id}/replies`), creating reviews and submitting reviews (`…/reviews/{id}/events`): **Pull requests: write**, with no alternative.

## 4. Body formats and terminal rendering

- GraphQL offers `body` (Markdown source), `bodyText` (plain text) and `bodyHTML` (rendered HTML) on all comment kinds (schema). In the probe, `bodyHTML` contained GitHub-specific markup (`<p dir="auto">`, `<code class="notranslate">`), and `bodyText` had stripped the Markdown formatting. REST exposes the same three through media types `raw+json` (default), `text+json` (`body_text`), `html+json` (`body_html`) and `full+json` (all three) (https://docs.github.com/en/rest/pulls/comments).
- For a TUI, render `body` with glamour. `bodyText` is a cheap fallback for one-line previews.
- **How gh configures glamour** (go-gh `v2.17.0` `pkg/markdown/markdown.go`, wrapped by cli/cli `pkg/markdown/markdown.go`):
  - `Render` replaces `\r\n` with `\n`, then always adds `glamour.WithEmoji()`, `glamour.WithPreservedNewLines()` and `glamour.WithTableWrap(false)`. It builds a new `glamour.NewTermRenderer` per call.
  - `WithTheme(theme)`: if `GLAMOUR_STYLE` is unset or `auto`, `light`/`dark` map to the built-in style paths. With accessible colors enabled, it uses `AccessibleStyleConfig` and the `terminal16` chroma formatter. Anything else maps to `notty`. Otherwise `GLAMOUR_STYLE` wins via `WithStylePath`.
  - `WithWrap(w)` is `glamour.WithWordWrap(w)`. cli/cli caps it at 120 columns unless `GH_MDWIDTH` overrides, and `0` disables wrapping. `WithoutIndentation()` zeroes `document` and `code_block` margins. `WithBaseURL` resolves relative links.
  - gh detects the theme once before starting the pager (`IOStreams.DetectTerminalTheme`, `pkg/iostreams/iostreams.go`) and passes `TerminalWidth()` as the wrap width (`pkg/cmd/pr/shared/comments.go`).
- **Dependency note:** go-gh `v2.17.0`'s markdown package imports `charm.land/glamour/v2`, the same module path family as MoonLink's `charm.land/bubbletea/v2` and `lipgloss/v2` (MoonLink `go.mod`). Using `github.com/cli/go-gh/v2/pkg/markdown` adds glamour transitively without a second Charm major version. Its fixed `light`/`dark` styles will not follow MoonLink's Catppuccin palette, though. A custom `ansi.StyleConfig` via `glamour.WithStyles` (the gh-dash approach below) is needed for theming.

## 5. Prior art: gh-dash

- **Fetch (PR):** the enriched PR query, `FetchPullRequest` via `resource(url:)`, selects `comments(last: 50, orderBy: {field: UPDATED_AT, direction: DESC})`, `reviewThreads(last: 50){ nodes{ id, isOutdated, originalLine, startLine, line, path, comments(first: 20){ nodes{author{login}, body, updatedAt, startLine, line}, totalCount } } }` and `reviews(last: 100){ nodes{author{login}, body, state, updatedAt} }`. The list-row query only selects `totalCount`s (`internal/data/prapi.go`). There is no pagination beyond those fixed windows.
  - *Caveat (probe):* combining `last` with `orderBy … DESC` returns the *least* recently updated items. On PR #14963, `comments(last:2, orderBy:{UPDATED_AT, DESC})` returned 2026-11-06 timestamps, and `first:2` with the same order returned 2026-11-09. So gh-dash's window is not "the newest 50".
- **Fetch (issue):** `comments(last: 15){ nodes{author{login}, body, updatedAt} }` is embedded in the search query (`internal/data/issueapi.go`).
- **Render:** `renderActivity` flattens every review-thread comment into a comment tagged with the thread's `path` and `line`, appends PR comments and reviews, and sorts everything ascending by `updatedAt`. Threading, resolved state and `isOutdated` are not displayed (`internal/tui/components/prview/activity.go`).
  - Each comment gets a rounded-border header with the author and elapsed time, plus a faint `path#lLINE` line for inline comments.
  - Reviews get a state glyph (PENDING / COMMENTED / APPROVED / CHANGES_REQUESTED) followed by "reviewed <ago>".
  - Before rendering, it strips HTML comments and every line containing `|` (`lineCleanupRegex` in `internal/tui/components/prview/prview.go`), which removes Markdown tables.
- **Markdown:** `GetMarkdownRenderer(width, ctx)` creates `glamour.NewTermRenderer(glamour.WithStyles(style), glamour.WithWordWrap(width))`. The style is a custom dark `ansi.StyleConfig` (`CustomDarkStyleConfig`) or `styles.LightStyleConfig`, chosen by detected background (`internal/tui/markdown/markdownRenderer.go`).
- **Write:** the `c` key opens a textarea, and the comment is posted by shelling out to `gh pr comment <n> -R <repo> -b <body>` (`internal/tui/components/tasks/pr.go` `CommentOnPR`, `internal/tui/keys/prKeys.go`). Approving runs `gh pr review --approve`. gh-dash has no thread reply, resolve or reaction actions.
