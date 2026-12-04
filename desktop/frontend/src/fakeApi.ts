import { vi } from "vitest";
import type { Api, IssueList, Sidebar } from "./api";

/**
 * A typed fake of the generated bindings: Sidebar resolves the sidebars
 * the test scripts, in order, and then the last one again; Issues resolves
 * issues(project, repo, all), by default an empty list. Each method records
 * its calls (vi.fn). menuRefresh() acts as View → Refresh in the app's menu.
 */
export function fakeApi(
  sidebars: Sidebar[] = [],
  issues: (project: string, repo: string, all: boolean) => IssueList = (project, repo, all) => ({
    project, repo, all, shown: 0, total: 0, rows: [],
  }),
) {
  const sidebar = vi.fn<Api["Sidebar"]>();
  if (sidebars.length > 0) sidebar.mockResolvedValue(sidebars[sidebars.length - 1]);
  for (const s of sidebars) sidebar.mockResolvedValueOnce(s);
  const listeners = new Set<() => void>();
  return {
    Sidebar: sidebar,
    Issues: vi.fn<Api["Issues"]>(async (project, repo, all) => issues(project, repo, all)),
    onRefresh: vi.fn<Api["onRefresh"]>((listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    }),
    menuRefresh: () => listeners.forEach((l) => l()),
  } satisfies Api & { menuRefresh(): void };
}
