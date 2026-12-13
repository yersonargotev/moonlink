import { vi } from "vitest";
import type { Api, Conversation, IssueList, ItemDetail, PullList, Sidebar, TodayList } from "./api";
import type { Tab } from "./tabs";

/**
 * A typed fake of the generated bindings: Sidebar resolves the sidebars
 * the test scripts, in order, and then the last one again; Issues resolves
 * issues(project, repo, all), by default an empty list; Today resolves
 * today(project, repo, all), by default three empty groups; UIState
 * resolves an empty remembered state, as on a first launch; Conversation
 * resolves conversation(project, ref), by default an empty one;
 * PullRequests resolves pulls(project, repo, all), by default an empty
 * list; Detail resolves detail(project, ref), by default the facts of
 * ref's row in issues or pulls (the whole project), as the service reads
 * them from the same snapshot; OpenURL does nothing; the writes succeed with the outcome the
 * service reports (CreateIssue makes <repo>#100); Repositories and CopyTargets
 * resolve none; Copy reports the value copied. Each method records its
 * calls (vi.fn). menuRefresh() acts
 * as View → Refresh in the app's menu, and menuTab(tab) as View → Issues,
 * PRs, or Today.
 */
export function fakeApi(
  sidebars: Sidebar[] = [],
  issues: (project: string, repo: string, all: boolean) => IssueList = (project, repo, all) => ({
    project, repo, all, shown: 0, total: 0, rows: [], statuses: [], statusGroups: {}, repositories: [],
  }),
  today: (project: string, repo: string, all: boolean) => TodayList = (_project, repo, all) => ({
    since: "Fri Jan 2", repo, all, shown: 0, total: 0, notice: "",
    groups: [
      { id: "in_progress", title: "In progress", rows: [] },
      { id: "up_next", title: "Up next", rows: [] },
      { id: "done", title: "Done since Friday", rows: [] },
    ],
  }),
  conversation: (project: string, ref: string) => Promise<Conversation> = async (_, ref) => ({
    ref, title: "", url: "", entries: [], pullRequests: [],
    description: { id: "", author: "", association: "", createdAt: "", edited: false, bodyHTML: "", url: "", hidden: false,
      hiddenLabel: "", reactions: "", review: "", reviewThreads: [] },
  }),
  pulls: (project: string, repo: string, all: boolean) => PullList = (project, repo, all) => ({
    project, repo, all, shown: 0, total: 0, rows: [], statuses: [], statusGroups: {},
  }),
  detail?: (project: string, ref: string) => Promise<ItemDetail>,
) {
  const rowDetail = async (project: string, ref: string): Promise<ItemDetail> => {
    const d: ItemDetail = {
      ref, kind: "issue", title: "", url: "", state: "open", review: "", checks: null, status: "", statusGroup: "", inProject: true,
      comments: 0, project, projectTitle: "", repo: ref.split("#")[0], parent: "", parentTitle: "", subIssues: null,
      assignees: [], labels: [], branches: [], pullRequests: [], author: "",
    };
    const issue = (issues(project, "", true).rows ?? []).find((r) => r.ref === ref);
    if (issue) return { ...d, title: issue.title, url: issue.url, state: issue.state, status: issue.status,
      statusGroup: issue.statusGroup, parent: issue.parent, subIssues: issue.subIssues, assignees: issue.assignees, labels: issue.labels };
    const pull = (pulls(project, "", true).rows ?? []).find((r) => r.ref === ref);
    if (pull) return { ...d, kind: "pull_request", title: pull.title, url: pull.url, state: pull.state, review: pull.review,
      status: pull.status, statusGroup: pull.statusGroup, inProject: pull.inProject, assignees: pull.assignees, labels: pull.labels };
    return d;
  };
  const sidebar = vi.fn<Api["Sidebar"]>();
  if (sidebars.length > 0) sidebar.mockResolvedValue(sidebars[sidebars.length - 1]);
  for (const s of sidebars) sidebar.mockResolvedValueOnce(s);
  const listeners = new Set<() => void>();
  const tabListeners = new Set<(tab: Tab) => void>();
  return {
    Sidebar: sidebar,
    Issues: vi.fn<Api["Issues"]>(async (project, repo, all) => issues(project, repo, all)),
    UIState: vi.fn<Api["UIState"]>().mockResolvedValue({ project: "", tab: "", panes: {} }),
    SaveUIState: vi.fn<Api["SaveUIState"]>().mockResolvedValue(),
    Today: vi.fn<Api["Today"]>(async (project, repo, all) => today(project, repo, all)),
    PullRequests: vi.fn<Api["PullRequests"]>(async (project, repo, all) => pulls(project, repo, all)),
    Conversation: vi.fn<Api["Conversation"]>(conversation),
    Detail: vi.fn<Api["Detail"]>(detail ?? rowDetail),
    OpenURL: vi.fn<Api["OpenURL"]>(async () => {}),
    SetStatus: vi.fn<Api["SetStatus"]>(async (_, ref, status) => `Set ${ref} to ${status}`),
    Assign: vi.fn<Api["Assign"]>(async (_, ref) => `Assigned alice to ${ref}`),
    Comment: vi.fn<Api["Comment"]>(async (_, ref) => `Commented on ${ref}: https://github.com/${ref.replace("#", "/issues/")}#issuecomment-1`),
    CreateIssue: vi.fn<Api["CreateIssue"]>(async (_, n) => {
      const url = `https://github.com/${n.repo}/issues/100`;
      return { ref: `${n.repo}#100`, url, mine: true, message: `Created ${n.repo}#100 ${url}`, problem: "" };
    }),
    Repositories: vi.fn<Api["Repositories"]>(async () => []),
    Link: vi.fn<Api["Link"]>(async (project, repo, link) => (link ? `Linked ${repo} to ${project}` : `Unlinked ${repo} from ${project}`)),
    CopyTargets: vi.fn<Api["CopyTargets"]>(async () => []),
    Copy: vi.fn<Api["Copy"]>(async (value) => `Copied ${value}`),
    onRefresh: vi.fn<Api["onRefresh"]>((listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    }),
    menuRefresh: () => listeners.forEach((l) => l()),
    onTab: vi.fn<Api["onTab"]>((listener) => {
      tabListeners.add(listener);
      return () => tabListeners.delete(listener);
    }),
    menuTab: (tab: Tab) => tabListeners.forEach((l) => l(tab)),
  } satisfies Api & { menuRefresh(): void; menuTab(tab: Tab): void };
}
