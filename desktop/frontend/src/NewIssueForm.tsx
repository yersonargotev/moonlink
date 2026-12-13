import { useState } from "react";
import type { Created, NewIssue } from "./api";

interface Props {
  /** The pinned project's title, or the pinned repository, for the heading. */
  title: string;
  /** The repositories an issue can be created in: a pinned repository's only one is fixed. */
  repositories: string[];
  /** The project's Status options; undefined in a pinned repository, where an issue has no Status. */
  statuses?: string[];
  /** The repository proposed first: the narrowed project repository, or "". */
  repo: string;
  /** Creates the issue; rejects when nothing was created. */
  onCreate(n: NewIssue): Promise<Created>;
  onCancel(): void;
}

/**
 * The new issue form in the detail Pane, as the TUI's n form: a project
 * repository, a title, a body, and a Status; in a pinned repository, the
 * repository is fixed and there is no Status. An error that created
 * nothing stays in the form with what was typed.
 */
export default function NewIssueForm({ title, repositories, statuses, repo, onCreate, onCancel }: Props) {
  const [draft, setDraft] = useState<NewIssue>({
    repo: repositories.find((r) => r.toLowerCase() === repo.toLowerCase()) ?? repositories[0] ?? "",
    title: "",
    body: "",
    status: "",
  });
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const set = (fields: Partial<NewIssue>) => setDraft((d) => ({ ...d, ...fields }));
  return (
    <form
      className="new-issue"
      aria-labelledby="new-issue-heading"
      onSubmit={(e) => {
        e.preventDefault();
        setSubmitting(true);
        setError("");
        onCreate(draft).catch((err: unknown) => {
          setSubmitting(false);
          setError(err instanceof Error ? err.message : String(err));
        });
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !submitting) onCancel();
      }}
    >
      <h2 id="new-issue-heading">New issue · {title}</h2>
      <label>
        Repository
        <select value={draft.repo} onChange={(e) => set({ repo: e.target.value })} disabled={submitting || !statuses}>
          {repositories.map((r) => (
            <option key={r} value={r}>
              {r}
            </option>
          ))}
        </select>
      </label>
      <label>
        Title
        <input value={draft.title} onChange={(e) => set({ title: e.target.value })} disabled={submitting} autoFocus />
      </label>
      <label>
        Body
        <textarea value={draft.body} onChange={(e) => set({ body: e.target.value })} disabled={submitting} rows={6} />
      </label>
      {statuses && (
        <label>
          Status
          <select value={draft.status} onChange={(e) => set({ status: e.target.value })} disabled={submitting}>
            <option value="">No Status</option>
            {statuses.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
        </label>
      )}
      {error && (
        <p role="alert" className="problem">
          {error}
        </p>
      )}
      <div className="form-buttons">
        <button type="button" onClick={onCancel} disabled={submitting}>
          Cancel
        </button>
        <button type="submit" disabled={submitting}>
          {submitting ? "Creating…" : "Create"}
        </button>
      </div>
    </form>
  );
}
