import { vi } from "vitest";
import type { Api, IssueList, Sidebar, TodayList } from "./api";

/**
 * A typed fake of the generated bindings: Sidebar resolves the sidebars
 * the test scripts, in order; Issues resolves issues(project, repo, all),
 * by default an empty list; Today resolves today(project, repo, all), by
 * default three empty groups; UIState resolves an empty remembered state, as
 * on a first launch. Each method records its calls (vi.fn).
 */
export function fakeApi(
  sidebars: Sidebar[] = [],
  issues: (project: string, repo: string, all: boolean) => IssueList = (project, repo, all) => ({
    project, repo, all, shown: 0, total: 0, rows: [],
  }),
  today: (project: string, repo: string, all: boolean) => TodayList = (_project, repo, all) => ({
    since: "Fri Jan 2", repo, all, shown: 0, total: 0, notice: "",
    groups: [
      { id: "in_progress", title: "In progress", rows: [] },
      { id: "up_next", title: "Up next", rows: [] },
      { id: "done", title: "Done since Friday", rows: [] },
    ],
  }),
) {
  const sidebar = vi.fn<Api["Sidebar"]>();
  for (const s of sidebars) sidebar.mockResolvedValueOnce(s);
  return {
    Sidebar: sidebar,
    Issues: vi.fn<Api["Issues"]>(async (project, repo, all) => issues(project, repo, all)),
    UIState: vi.fn<Api["UIState"]>().mockResolvedValue({ project: "", tab: "", panes: {} }),
    SaveUIState: vi.fn<Api["SaveUIState"]>().mockResolvedValue(),
    Today: vi.fn<Api["Today"]>(async (project, repo, all) => today(project, repo, all)),
  } satisfies Api;
}