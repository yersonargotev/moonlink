import type { IssueList, IssueRow, Label, PullList, PullRow, TodayGroup, TodayList } from "./api";

/**
 * The list search (⌘F), as the TUI's filter (internal/board's matches): a
 * row matches when its reference, title, Status, an assignee, or a Label
 * name contains the text, ignoring case and the spaces around it. Today
 * rows carry no Labels.
 */
export function matches(
  row: { ref: string; title: string; status: string; assignees: string[] | null; labels?: Label[] | null },
  text: string,
) {
  const t = text.trim().toLowerCase();
  if (!t) return true;
  return [row.ref, row.title, row.status, ...(row.assignees ?? []), ...(row.labels ?? []).map((l) => l.name)].some((f) =>
    f.toLowerCase().includes(t),
  );
}

/** An Issues tree row the search kept; context when it does not match itself but a row under it does. */
export type SearchedIssue = IssueRow & { context?: boolean };

/**
 * The Issues tree (every parent before its children) pruned to the rows
 * that match text and their ancestors, the ancestors that do not match as
 * context, as the TUI's pruneToMatches does. Ups and children are
 * recomputed for the kept rows.
 */
export function searchIssues(rows: IssueRow[], text: string): SearchedIssue[] {
  if (!text.trim()) return rows;
  const keep = rows.map((r) => matches(r, text));
  for (let i = rows.length - 1; i >= 0; i--) if (keep[i] && rows[i].up >= 0) keep[rows[i].up] = true;
  const at: number[] = [];
  const out: SearchedIssue[] = [];
  rows.forEach((r, i) => {
    if (!keep[i]) return;
    const up = r.up >= 0 ? at[r.up] : -1;
    if (up >= 0) out[up] = { ...out[up], children: true };
    at[i] = out.length;
    out.push({ ...r, up, children: false, context: !matches(r, text) });
  });
  return out;
}

/** The pull requests that match text. */
export const searchPulls = (rows: PullRow[], text: string) => rows.filter((r) => matches(r, text));

/** The Today groups, each with only its rows that match text. */
export const searchToday = (groups: TodayGroup[], text: string) =>
  groups.map((g) => ({ ...g, rows: (g.rows ?? []).filter((r) => matches(r, text)) }));

/** The Issues tab's list as the search leaves it, shown counting the matches, not their context. */
export function searchedIssues(list: IssueList, text: string): Omit<IssueList, "rows"> & { rows: SearchedIssue[] } {
  if (!text.trim()) return { ...list, rows: list.rows ?? [] };
  const rows = searchIssues(list.rows ?? [], text);
  return { ...list, rows, shown: rows.filter((r) => !r.context).length };
}

/** The PRs tab's list as the search leaves it. */
export function searchedPulls(list: PullList, text: string): PullList {
  if (!text.trim()) return list;
  const rows = searchPulls(list.rows ?? [], text);
  return { ...list, rows, shown: rows.length };
}

/** Today as the search leaves it. */
export function searchedToday(list: TodayList, text: string): TodayList {
  if (!text.trim()) return list;
  const groups = searchToday(list.groups ?? [], text);
  return { ...list, groups, shown: groups.reduce((n, g) => n + g.rows.length, 0) };
}
