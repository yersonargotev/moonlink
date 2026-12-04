import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi } from "./fakeApi";
import type { IssueList, IssueRow, PinnedProject, PullList, PullRow, Sidebar } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [],
};
const sideProject: PinnedProject = {
  ref: "alice-labs/3", owner: "alice-labs", number: 3, title: "Side project",
  url: "https://github.com/orgs/alice-labs/projects/3", profile: "personal", repos: [],
};
const sidebar: Sidebar = { onboarding: null, all: true, projects: [roadmap, sideProject] };

function issue(ref: string, title: string, fields: Partial<IssueRow> = {}): IssueRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/issues/${number}`, state: "open",
    status: "", statusGroup: "", assignees: [], parent: "", subIssues: null, depth: 0, up: -1, children: false,
    updatedAt: "", ...fields,
  };
}

function pull(ref: string, title: string, fields: Partial<PullRow> = {}): PullRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/pull/${number}`, state: "open", review: "",
    status: "", statusGroup: "", inProject: true, assignees: [], updatedAt: "", ...fields,
  };
}

// A parent over a sub-issue, then two more issues, as Issues serves them.
function issues(project: string, repo: string, all: boolean): IssueList {
  const rows = project === "acme/12"
    ? [
        issue("acme/web#18", "Login revamp", { status: "In Progress", statusGroup: "in_progress", assignees: ["alice"],
          subIssues: { completed: 0, total: 1 }, children: true }),
        issue("acme/web#19", "Login form", { parent: "acme/web#18", depth: 1, up: 0, assignees: ["carol"] }),
        issue("acme/api#5", "Rate limit search", { status: "Todo", statusGroup: "up_next", assignees: ["bob"] }),
        issue("acme/web#30", "Dark mode"),
      ]
    : [issue("alice-labs/a#1", "Write the README")];
  return { project, repo, all, shown: rows.length, total: rows.length, rows, statuses: ["Todo", "In Progress", "Done"],
    repositories: ["acme/web"] };
}

function pulls(project: string, repo: string, all: boolean): PullList {
  const rows = project === "acme/12"
    ? [pull("acme/web#50", "Rotate session keys", { review: "requested" }), pull("acme/api#19", "Cache search results")]
    : [];
  return { project, repo, all, shown: rows.length, total: rows.length, rows };
}

const app = () => fakeApi([sidebar], issues, undefined, undefined, pulls);

describe("Keyboard", () => {
  it("switches Tabs with ⌘1, ⌘2, and ⌘3, and from the View menu, remembering the Tab", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    await screen.findByRole("tree", { name: "Issues" });

    await user.keyboard("{Meta>}2{/Meta}");
    expect(screen.getByRole("tab", { name: "PRs", selected: true })).toBeInTheDocument();
    expect(await screen.findByRole("listbox", { name: "Pull requests" })).toBeInTheDocument();

    await user.keyboard("{Meta>}3{/Meta}");
    expect(screen.getByRole("tab", { name: "Today", selected: true })).toBeInTheDocument();
    expect(api.SaveUIState).toHaveBeenLastCalledWith(expect.objectContaining({ tab: "today" }));

    act(() => api.menuTab("issues"));
    expect(screen.getByRole("tab", { name: "Issues", selected: true })).toBeInTheDocument();
    expect(api.SaveUIState).toHaveBeenLastCalledWith(expect.objectContaining({ tab: "issues" }));
  });
});
