import type { IssueRow, PullRow, TodayGroup } from "./api";

/**
 * The list search (⌘F), as the TUI's filter (internal/board's matches): a
 * row matches when its reference, title, Status, or an assignee contains
 * the text, ignoring case and the spaces around it.
 */
export function matches(row: { ref: string; title: string; status: string; assignees: string[] | null }, text: string) {
  const t = text.trim().toLowerCase();
  if (!t) return true;
  return [row.ref, row.title, row.status, ...(row.assignees ?? [])].some((f) => f.toLowerCase().includes(t));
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
