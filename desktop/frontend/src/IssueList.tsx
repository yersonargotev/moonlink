import { useRef, type CSSProperties } from "react";
import type { IssueList as IssueListData, IssueRow } from "./api";
import { Assignees, LabelsCell, rowName, useLabelFit } from "./labels";
import type { SearchedIssue } from "./search";

interface Props {
  /** The list, its rows pruned by the search, if any (searching). */
  list: Omit<IssueListData, "rows"> & { rows: SearchedIssue[] | null };
  /** The search is in use: an empty list has nothing matching, and nothing folds. */
  searching?: boolean;
  /** Issue refs collapsed over their sub-issues. */
  collapsed: ReadonlySet<string>;
  onFold(ref: string, collapsed: boolean): void;
  /** Switch the scope to the whole project. */
  onShowAll(): void;
  /** When the list was read, for each issue's age. */
  now: Date;
  /** The selected issue's ref, whose conversation the detail Pane shows. */
  selected?: string;
  onSelect(ref: string): void;
}

/**
 * The Issues tab's list: the project's issues as a tree, each sub-issue
 * under its parent issue, which folds over it and shows its sub-issue
 * progress, as in the TUI (internal/tui/tree.go). A root whose parent is
 * not in the list names it ("↳ #<n>"). Labels have a column of their own
 * after the title. My work's flat list adds the profile each row is read
 * as.
 */
export default function IssueList({ list, searching, collapsed, onFold, onShowAll, now, selected, onSelect }: Props) {
  const ref = useRef<HTMLUListElement>(null);
  useLabelFit(ref);
  const rows = list.rows ?? [];
  if (rows.length === 0) {
    if (!list.all && !searching && list.total > 0) {
      return (
        <div className="empty">
          <p className="muted">
            {list.total === 1 ? "The only issue is not yours." : `None of the ${list.total} issues are yours.`}
          </p>
          <button type="button" onClick={onShowAll}>Show all</button>
        </div>
      );
    }
    return <p className="muted">No issues</p>;
  }
  const severalRepos = rows.some((r) => r.repo.toLowerCase() !== rows[0].repo.toLowerCase());
  const profiles = rows.some((r) => r.profile); // My work: each row is read as its own profile
  const shown = visible(rows, collapsed);
  const focusable = shown.some(({ row }) => row.ref === selected) ? selected : shown[0]?.row.ref;
  return (
    <ul ref={ref} role="tree" aria-label="Issues" className="issues">
      {shown.map(({ row, index }) => {
        const open = row.children && !collapsed.has(row.ref);
        const parent = row.up < 0 && row.parent ? row.parent : "";
        const progress = row.subIssues;
        return (
          <li
            key={row.ref}
            role="treeitem"
            aria-label={rowName(row)}
            aria-level={row.depth + 1}
            aria-expanded={row.children ? open : undefined}
            aria-selected={row.ref === selected}
            className={row.context ? `issue state-${row.state} context` : `issue state-${row.state}`}
            data-index={index}
            data-row={row.ref}
            data-parent={row.up >= 0 ? rows[row.up].ref : undefined}
            tabIndex={row.ref === focusable ? 0 : -1}
            onClick={(e) => {
              if (!(e.target as Element).closest("button")) onSelect(row.ref);
            }}
          >
            {row.children && !searching ? (
              <button
                type="button"
                className="fold"
                tabIndex={-1}
                aria-label={`${open ? "Collapse" : "Expand"} #${row.number}`}
                onClick={() => onFold(row.ref, open)}
              >
                {open ? "▾" : "▸"}
              </button>
            ) : (
              <span className="fold" />
            )}
            <span className="number">#{row.number}</span>
            <span className={row.children ? "title parent" : "title"} style={{ "--depth": row.depth } as CSSProperties}>
              {parent && <span className="hint">↳ #{parent.split("#")[1]}</span>}
              <span className="title-text">{row.title}</span>
              {progress && (
                <span className={progress.completed === progress.total ? "progress complete" : "progress"}>
                  {progress.completed}/{progress.total}
                </span>
              )}
            </span>
            <LabelsCell labels={row.labels} />
            {severalRepos && <span className="repo-col">{row.repo}</span>}
            {profiles && <span className="profile-col muted">{row.profile}</span>}
            <Assignees logins={row.assignees} />
            <span className={row.statusGroup ? `status status-${row.statusGroup.replace("_", "-")}` : "status"}>
              {row.status}
            </span>
            <span className="age">{age(now, row.updatedAt)}</span>
          </li>
        );
      })}
    </ul>
  );
}

/** The rows not under a collapsed parent, with their index in rows. */
function visible<R extends IssueRow>(rows: R[], collapsed: ReadonlySet<string>) {
  const hidden: boolean[] = [];
  const out: { row: R; index: number }[] = [];
  rows.forEach((row, i) => {
    const up = rows[row.up];
    hidden[i] = !!up && (hidden[row.up] || collapsed.has(up.ref));
    if (!hidden[i]) out.push({ row, index: i });
  });
  return out;
}

/** How long ago updated (RFC 3339) was, as the TUI shows it: now, 5m, 3h, 2d, 4w, 1y. */
export function age(now: Date, updated: string): string {
  if (!updated) return "";
  const minute = 60_000, hour = 60 * minute, day = 24 * hour, week = 7 * day;
  const d = now.getTime() - new Date(updated).getTime();
  if (d < minute) return "now";
  if (d < hour) return `${Math.floor(d / minute)}m`;
  if (d < day) return `${Math.floor(d / hour)}h`;
  if (d < week) return `${Math.floor(d / day)}d`;
  if (d < 52 * week) return `${Math.floor(d / week)}w`;
  return `${Math.max(Math.floor(d / (365 * day)), 1)}y`;
}
