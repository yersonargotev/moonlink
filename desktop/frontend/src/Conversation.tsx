import { useEffect, useState } from "react";
import type { Api, Conversation as ConversationData, Message, ReviewThread as ReviewThreadData } from "./api";
import { age } from "./IssueList";
import { sanitize } from "./sanitize";

type Load =
  | { state: "loading" }
  | { state: "failed"; error: string }
  | { state: "loaded"; conversation: ConversationData; at: Date };

interface Props {
  api: Api;
  /** The pinned project the item was selected in. */
  project: string;
  /** The item's "<owner>/<repo>#<number>". */
  item: string;
}

/**
 * The detail Pane's conversation: the item's title, its related pull
 * requests, then its description and entries in order, each rendered from
 * GitHub's HTML after sanitizing it. A hidden message is folded to one
 * line, as in the TUI, and expands on demand. A review shows its verdict
 * and the review threads it opened, each folded over its diff hunk and
 * comments; resolved and outdated ones start folded. Links open in the default
 * browser through the window's click handler (links.ts).
 */
export default function Conversation({ api, project, item }: Props) {
  const [load, setLoad] = useState<Load>({ state: "loading" });
  useEffect(() => {
    let stale = false;
    setLoad({ state: "loading" });
    api.Conversation(project, item).then(
      (conversation) => !stale && setLoad({ state: "loaded", conversation, at: new Date() }),
      (err: unknown) => !stale && setLoad({ state: "failed", error: err instanceof Error ? err.message : String(err) }),
    );
    return () => {
      stale = true;
    };
  }, [api, project, item]);

  if (load.state === "loading") {
    return <p className="muted" aria-live="polite">Loading the conversation of {item}…</p>;
  }
  if (load.state === "failed") {
    return (
      <div role="alert" className="problem">
        <p>MoonLink could not load the conversation: {load.error}</p>
      </div>
    );
  }
  const c = load.conversation;
  const prs = c.pullRequests ?? [];
  return (
    <div className="conversation">
      <header>
        <h2>{c.title}</h2>
        <p className="muted">
          <a href={c.url}>{c.ref}</a>
        </p>
      </header>
      {prs.length > 0 && (
        <section className="related">
          <h3 id="related-prs">Pull requests</h3>
          <ul role="list" aria-labelledby="related-prs">
            {prs.map((p) => (
              <li key={p.ref}>
                <a href={p.url}>#{p.ref.split("#")[1]}</a> {p.title}
                {p.state && <span className={`pr-state ${p.state}`}> {p.state}</span>}
                {p.ref.split("#")[0] !== c.ref.split("#")[0] && <span className="muted"> {p.ref.split("#")[0]}</span>}
              </li>
            ))}
          </ul>
        </section>
      )}
      <div role="feed" aria-label="Conversation" aria-busy="false" className="entries">
        <Entry message={c.description} now={load.at} description place={[1, (c.entries ?? []).length + 1]} />
        {(c.entries ?? []).map((m, i) => (
          <Entry key={m.id || i} message={m} now={load.at} place={[i + 2, (c.entries ?? []).length + 1]} />
        ))}
      </div>
    </div>
  );
}

/**
 * One message: its header (with a review's verdict), then its body,
 * reactions, and a review's review threads, or folded to its hidden line.
 */
function Entry({ message: m, now, description = false, place }: {
  message: Message; now: Date; description?: boolean;
  /** In the feed: its position and the feed's size (WAI-ARIA feed); left out for a review thread's comment. */
  place?: [number, number];
}) {
  const [open, setOpen] = useState(false);
  const shown = !m.hidden || open;
  const details = [m.association, age(now, m.createdAt), m.edited ? "edited" : ""].filter(Boolean);
  return (
    <article
      aria-label={m.author}
      aria-posinset={place?.[0]}
      aria-setsize={place?.[1]}
      tabIndex={place ? (place[0] === 1 ? 0 : -1) : undefined}
      className={m.hidden ? "entry hidden" : "entry"}
    >
      {m.hidden ? (
        <button type="button" className="entry-head fold-head" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? "▾ " : "▸ "}
          {m.hiddenLabel} · {m.author}
          {open && details.length > 0 && <span className="muted"> · {details.join(" · ")}</span>}
        </button>
      ) : (
        <div className="entry-head">
          <span className="author">{m.author}</span>
          {m.review && (
            <>
              <span className="muted"> · </span>
              <span className={`verdict verdict-${m.review.replace(" ", "-")}`}>{m.review}</span>
            </>
          )}
          {details.length > 0 && <span className="muted"> · {details.join(" · ")}</span>}
        </div>
      )}
      {shown &&
        (m.bodyHTML.trim() ? (
          <div className="markdown-body" dangerouslySetInnerHTML={{ __html: sanitize(m.bodyHTML) }} />
        ) : (
          description && <p className="muted">No description provided.</p>
        ))}
      {shown && m.reactions && <p className="reactions muted">{m.reactions}</p>}
      {shown && (m.reviewThreads ?? []).map((t) => <ReviewThread key={t.id} thread={t} now={now} />)}
    </article>
  );
}

/**
 * A review thread, as in the TUI: a fold header (anchor, resolved,
 * outdated, and while folded how many comments it holds) over the end of
 * its diff hunk and its comments.
 */
function ReviewThread({ thread: t, now }: { thread: ReviewThreadData; now: Date }) {
  const [open, setOpen] = useState(!t.folded);
  const comments = t.comments ?? [];
  const tail = [
    t.resolved ? "resolved" : "",
    t.outdated ? "outdated" : "",
    open ? "" : comments.length === 1 ? "1 comment" : `${comments.length} comments`,
  ].filter(Boolean);
  const diff = t.diff ?? [];
  return (
    <section className="review-thread">
      <button type="button" className="fold-head" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className="muted">{open ? "▾ " : "▸ "}</span>
        <span className="anchor">{t.anchor}</span>
        {tail.length > 0 && <span className="muted"> · {tail.join(" · ")}</span>}
      </button>
      {open && (
        <>
          {diff.length > 0 && (
            <pre role="region" aria-label={`Diff of ${t.anchor}`} className="diff">
              {diff.map((l, i) => (
                <span key={i} className={diffClass(l)}>
                  {l}
                  {"\n"}
                </span>
              ))}
            </pre>
          )}
          {comments.map((c, i) => (
            <Entry key={c.id || i} message={c} now={now} />
          ))}
        </>
      )}
    </section>
  );
}

/** The color class of a diff line, by its first character, as the TUI colors it. */
function diffClass(line: string): string {
  if (line.startsWith("@@")) return "diff-hunk";
  if (line.startsWith("+")) return "diff-added";
  if (line.startsWith("-")) return "diff-deleted";
  return "diff-context";
}
