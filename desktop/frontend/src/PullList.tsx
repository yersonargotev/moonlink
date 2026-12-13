import { useRef } from "react";
import type { PullList as PullListData } from "./api";
import { age } from "./IssueList";
import { checksClass } from "./checks";
import { LabelsCell, rowName, useLabelFit } from "./labels";

interface Props {
  list: PullListData;
  /** The search is in use: an empty list has nothing matching. */
  searching?: boolean;
  /** Switch the scope to the whole project. */
  onShowAll(): void;
  /** When the list was read, for each pull request's age. */
  now: Date;
  /** The selected pull request's ref, whose conversation the detail Pane shows. */
  selected?: string;
  onSelect(ref: string): void;
}

/**
 * The PRs tab's list: the project's pull requests, then its related pull
 * requests, each with its state (a glyph in the gutter), its Labels, its
 * review as shown to the user ("requested" for a review request for them),
 * its checks cell (a glyph for the worst of conflict, failing, pending,
 * passing), Status, and age, as in the TUI (internal/tui/items.go). The
 * repository column is left out when every row shares it; My work adds the
 * profile each row is read as.
 */
export default function PullList({ list, searching, onShowAll, now, selected, onSelect }: Props) {
  const ref = useRef<HTMLUListElement>(null);
  useLabelFit(ref);
  const rows = list.rows ?? [];
  if (rows.length === 0) {
    if (!list.all && !searching && list.total > 0) {
      return (
        <div className="empty">
          <p className="muted">
            {list.total === 1 ? "The only pull request is not yours." : `None of the ${list.total} pull requests are yours.`}
          </p>
          <button type="button" onClick={onShowAll}>
            Show all
          </button>
        </div>
      );
    }
    return <p className="muted">No pull requests</p>;
  }
  const severalRepos = rows.some((r) => r.repo.toLowerCase() !== rows[0].repo.toLowerCase());
  const profiles = rows.some((r) => r.profile); // My work: each row is read as its own profile
  const focusable = rows.some((r) => r.ref === selected) ? selected : rows[0].ref;
  return (
    <ul ref={ref} role="listbox" aria-label="Pull requests" className="issues pulls">
      {rows.map((row) => (
        <li
          key={row.ref}
          role="option"
          aria-label={rowName(row)}
          aria-selected={row.ref === selected}
          data-row={row.ref}
          tabIndex={row.ref === focusable ? 0 : -1}
          className={`issue pull state-${row.state}`}
          onClick={() => onSelect(row.ref)}
        >
          <span className={`pr-state ${row.state}`} title={row.state}>
            {row.state}
          </span>
          <span className="number">#{row.number}</span>
          <span className="title">
            <span className="title-text">{row.title}</span>
          </span>
          <LabelsCell labels={row.labels} />
          {severalRepos && <span className="repo-col">{row.repo}</span>}
          {profiles && <span className="profile-col muted">{row.profile}</span>}
          <span className={row.review ? `review review-${row.review}` : "review"}>{row.review}</span>
          <span className={checksClass(row.checks)} title={row.checks || undefined}>
            {row.checks}
          </span>
          <span className={row.statusGroup ? `status status-${row.statusGroup.replace("_", "-")}` : "status"}>
            {row.status}
          </span>
          <span className="age">{age(now, row.updatedAt)}</span>
        </li>
      ))}
    </ul>
  );
}
