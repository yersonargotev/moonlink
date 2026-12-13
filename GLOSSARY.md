# MoonLink

A terminal UI and CLI for working GitHub Projects (v2), issues, and pull requests across several GitHub accounts and organizations.

## Language

**Profile**:
A GitHub account on one host, together with the organizations whose projects are reached through that account and the collaborator owners whose repositories it reaches.
_Avoid_: Account, identity, login (when meaning the whole binding)

**Acting profile**:
The profile an action on GitHub runs as: the profile whose organizations, user, or collaborator owners include the owner of the repository it acts on; when no profile includes that owner, or the action names no repository, the profile saved with the repository's pin, else the profile whose My work found the item, else the profile the user names.
_Avoid_: Active account (that is gh's active login, which MoonLink never acts as), current profile

**Collaborator owner**:
An organization or user whose repositories a profile's account reaches as an outside collaborator, not as a member. The profile acts on its repositories as on its organizations', but has no projects or SSO of it.
_Avoid_: Organization (that is one the account belongs to), guest org

**Pinned project**:
A project the user chose to show in the sidebar of the TUI and the desktop app.
_Avoid_: Favorite, saved project, bookmark

**Pinned repository**:
A repository the user chose to show in the sidebar, with all of its issues and pull requests, whether or not they belong to a project.
_Avoid_: Project repository (that is a repository reached through a pinned project), favorite repo, watched repo

**Scope**:
What lists and Today show: `mine` (issues assigned to the profile's user, pull requests they authored, and open pull requests with a review request for them) or `all` (the whole project or pinned repository); My work is always `mine`. Scope says whose an item is, never whether it is open or closed.
_Avoid_: Filter, view, mode, pending

**Review request**:
A standing request for a named user to review a pull request, draft or not. GitHub drops it when that user submits a review and restores it when they are asked again. One left unanswered on a merged or closed pull request no longer counts. A request made to a team is not one.
_Avoid_: Reviewer (that is anyone who reviewed), pending review

**Item**:
An issue or pull request MoonLink shows, whether or not it belongs to a project.
_Avoid_: Card, ticket, task

**My work**:
For every profile, the items that are its user's under the `mine` scope anywhere on GitHub, not only in pinned projects.
_Avoid_: Inbox, notifications (GitHub's notification inbox is a different thing), assigned work

**Draft issue**:
A project entry that has only a title and a body and belongs to no repository, so it has no item reference. It is not an item, and MoonLink does not show it.
_Avoid_: Draft (alone: a draft pull request is a different thing), note, card

**Related pull request**:
A pull request that is not an item of a project but closes one of its issues or is open in one of its project repositories; the PRs views list it after the project's own, without a project Status.
_Avoid_: Linked PR (that is only the closing kind), external PR

**Item reference**:
The short form `<owner>/<repo>#<number>` that names one item, which GitHub links automatically in comments.
_Avoid_: Ref, key, ID

**Project repository**:
A repository that has at least one item in a pinned project; choosing one in the sidebar narrows every list to that repository's items (in Today, only that project's rows).
_Avoid_: Linked repo (that is GitHub's separate, often incomplete, list), repo filter

**Sub-issue**:
An issue that GitHub records as a child of another issue, its **parent issue**. Parents and sub-issues may live in different repositories.
_Avoid_: Child task, subtask, nested issue

**Sub-issue progress**:
How many of a parent issue's sub-issues are closed out of the total, counting sub-issues outside the project.
_Avoid_: Completion, percent done

**Previous working day**:
The most recent Monday to Friday before today, local time: yesterday from Tuesday to Friday, Friday on Saturday, Sunday, and Monday. Today's Done group starts at its start; there is no holiday calendar.
_Avoid_: Yesterday (it is only yesterday from Tuesday to Saturday), last business day

**Pane**:
One of the three regions of a MoonLink interface, the TUI or the desktop app, that can hold the focus: the sidebar, the list, or the detail.
_Avoid_: Panel, window, view (when meaning a region)

**Tab**:
One of the three views the list pane can show: Issues, PRs, or Today.
_Avoid_: Pane, page, screen

**Fold**:
The collapsed or expanded state of a row that has rows under it: a pinned project over its project repositories, a parent issue over its sub-issues, or in a conversation a review thread over its diff hunk and comments, or a hidden message over its body.
_Avoid_: Toggle, accordion

**Conversation**:
An item's description followed, in the order they were written, by its comments and, on a pull request, its reviews.
_Avoid_: Timeline (GitHub's term, which also holds events), discussion (GitHub Discussions is a different thing), thread (alone)

**Entry**:
One of a conversation's comments or reviews, after the description, in the order they were written.
_Avoid_: Event (GitHub's timeline term), item (that is an issue or pull request), post

**Message**:
The authored text of a description, comment, review, or review thread comment: its author, when it was written, its Markdown body, and its reactions. GitHub can hide one.
_Avoid_: Post, body (that is only its text)

**Comment**:
A top-level message in an item's conversation, not anchored to code.
_Avoid_: Note, reply (that is a message inside a review thread)

**Review**:
A reviewer's verdict on a pull request (approved, changes requested, or commented), with optional text and the review threads it opened.
_Avoid_: Approval (that is one kind of review)

**Review thread**:
The comments anchored to one place in a pull request's diff: the first one and its replies, which can be resolved or outdated.
_Avoid_: Inline comment, code comment, thread (alone)

**Label**:
A named, colored tag that GitHub puts on an issue or pull request.
_Avoid_: Tag, category

**Checks**:
The combined result of the CI checks and commit statuses on an open pull request's latest commit: passing, failing, or pending. A pull request with none has no Checks.
_Avoid_: CI, build, pipeline

**Conflict**:
An open pull request whose branch GitHub cannot merge automatically into its base.
_Avoid_: Merge error, blocked (GitHub's "blocked" means something else)

**Agent guide**:
The text MoonLink gives a coding agent to teach it the CLI, written for the installed version.
_Avoid_: Skill (that is the wrapper an agent installs to reach the guide), prompt, manual

**Package**:
A set of agent skills and instructions that a repository declares as a dependency and that APM installs into that repository.
_Avoid_: Skill (that is MoonLink's own wrapper), plugin, extension
