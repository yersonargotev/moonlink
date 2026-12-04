import { vi } from "vitest";
import type { Api, Conversation, IssueList, Sidebar } from "./api";

/**
 * A typed fake of the generated bindings: Sidebar resolves the sidebars
 * the test scripts, in order; Issues resolves issues(project, repo, all),
 * by default an empty list; Conversation resolves conversation(project,
 * ref), by default an empty one; OpenURL does nothing. Each method records
 * its calls (vi.fn).
 */
export function fakeApi(
  sidebars: Sidebar[] = [],
  issues: (project: string, repo: string, all: boolean) => IssueList = (project, repo, all) => ({
    project, repo, all, shown: 0, total: 0, rows: [],
  }),
  conversation: (project: string, ref: string) => Promise<Conversation> = async (_, ref) => ({
    ref, title: "", url: "", entries: [], pullRequests: [],
    description: { id: "", author: "", association: "", createdAt: "", edited: false, bodyHTML: "", url: "", hidden: false,
      hiddenLabel: "", reactions: "" },
  }),
) {
  const sidebar = vi.fn<Api["Sidebar"]>();
  for (const s of sidebars) sidebar.mockResolvedValueOnce(s);
  return {
    Sidebar: sidebar,
    Issues: vi.fn<Api["Issues"]>(async (project, repo, all) => issues(project, repo, all)),
    Conversation: vi.fn<Api["Conversation"]>(conversation),
    OpenURL: vi.fn<Api["OpenURL"]>(async () => {}),
  } satisfies Api;
}
