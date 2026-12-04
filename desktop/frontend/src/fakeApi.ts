import { vi } from "vitest";
import type { Api, IssueList, Sidebar } from "./api";

/**
 * A typed fake of the generated bindings: Sidebar resolves the sidebars
 * the test scripts, in order; Issues resolves issues(project, repo, all),
 * by default an empty list. Each method records its calls (vi.fn).
 */
export function fakeApi(
  sidebars: Sidebar[] = [],
  issues: (project: string, repo: string, all: boolean) => IssueList = (project, repo, all) => ({
    project, repo, all, shown: 0, total: 0, rows: [],
  }),
) {
  const sidebar = vi.fn<Api["Sidebar"]>();
  for (const s of sidebars) sidebar.mockResolvedValueOnce(s);
  return {
    Sidebar: sidebar,
    Issues: vi.fn<Api["Issues"]>(async (project, repo, all) => issues(project, repo, all)),
  } satisfies Api;
}
