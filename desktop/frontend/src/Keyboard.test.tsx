import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { IssueList, IssueRow, PinnedProject, PullList, PullRow, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [],
};
const sideProject: PinnedProject = {
  ref: "alice-labs/3", owner: "alice-labs", number: 3, title: "Side project",
  url: "https://github.com/orgs/alice-labs/projects/3", profile: "personal", repos: [],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: true, projects: [roadmap, sideProject] };

function issue(ref: string, title: string, fields: Partial<IssueRow> = {}): IssueRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/issues/${number}`, state: "open",
    status: "", statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1, children: false,
    updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

function pull(ref: string, title: string, fields: Partial<PullRow> = {}): PullRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/pull/${number}`, state: "open", review: "",
    checks: "", status: "", statusGroup: "", inProject: true, assignees: [], labels: [], updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

// A parent over a sub-issue, then two more issues, as Issues serves them.
function issues(source: Source, repo: string, all: boolean): IssueList {
  const rows = source.ref === "acme/12"
    ? [
        issue("acme/web#18", "Login revamp", { status: "In Progress", statusGroup: "in_progress", assignees: ["alice"],
          subIssues: { completed: 0, total: 1 }, children: true }),
        issue("acme/web#19", "Login form", { parent: "acme/web#18", depth: 1, up: 0, assignees: ["carol"] }),
        issue("acme/api#5", "Rate limit search", { status: "Todo", statusGroup: "up_next", assignees: ["bob"] }),
        issue("acme/web#30", "Dark mode"),
      ]
    : [issue("alice-labs/a#1", "Write the README")];
  const shown = all ? rows : rows.filter((r) => !r.assignees?.includes("carol")); // carol's are not mine
  return { source, repo, all, shown: shown.length, total: rows.length, rows: shown, cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } } },
    repositories: ["acme/web"] };
}

function pulls(source: Source, repo: string, all: boolean): PullList {
  const rows = source.ref === "acme/12"
    ? [pull("acme/web#50", "Rotate session keys", { review: "requested" }), pull("acme/api#19", "Cache search results")]
    : [];
  return { source, repo, all, shown: rows.length, total: rows.length, rows, cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } } } };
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

  it("moves through the list with j and k as in the TUI, opening each item, skipping folded sub-issues", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    const list = await screen.findByRole("tree", { name: "Issues" });

    await user.keyboard("j");
    const first = within(list).getByRole("treeitem", { name: /Login revamp/ });
    expect(first).toHaveAttribute("aria-selected", "true");
    expect(first).toHaveFocus();
    expect(api.Conversation).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#18");

    await user.keyboard("jj");
    expect(within(list).getByRole("treeitem", { name: /Rate limit search/ })).toHaveFocus();
    await user.keyboard("k");
    expect(within(list).getByRole("treeitem", { name: /Login form/ })).toHaveAttribute("aria-selected", "true");

    await user.keyboard("{ArrowLeft}"); // on a sub-issue: to its parent, as h does in the TUI
    expect(first).toHaveFocus();
    await user.keyboard("h"); // on a parent: fold it
    expect(first).toHaveAttribute("aria-expanded", "false");
    await user.keyboard("j");
    expect(within(list).getByRole("treeitem", { name: /Rate limit search/ })).toHaveAttribute("aria-selected", "true");
    await user.keyboard("kl");
    expect(first).toHaveAttribute("aria-expanded", "true");
  });

  it("moves through the PRs with j and k, and leaves j and k typed in a field alone", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    await screen.findByRole("tree", { name: "Issues" });
    await user.keyboard("{Meta>}2{/Meta}");
    const list = await screen.findByRole("listbox", { name: "Pull requests" });

    await user.keyboard("jj");
    expect(within(list).getByRole("option", { name: /Cache search results/ })).toHaveAttribute("aria-selected", "true");
    await user.keyboard("{ArrowUp}");
    expect(within(list).getByRole("option", { name: /Rotate session keys/ })).toHaveFocus();

    await user.keyboard("{Meta>}1{/Meta}");
    await user.click(await screen.findByRole("treeitem", { name: /Dark mode/ }));
    await user.type(await screen.findByRole("textbox", { name: "Comment" }), "jk");
    expect(screen.getByRole("treeitem", { name: /Dark mode/ })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("textbox", { name: "Comment" })).toHaveValue("jk");
  });

  it("searches the list with ⌘F as the TUI's filter does: key, title, Status, and assignees, with ancestors for context", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    const list = await screen.findByRole("tree", { name: "Issues" });
    expect(screen.queryByRole("searchbox")).not.toBeInTheDocument();

    await user.keyboard("{Meta>}f{/Meta}");
    const search = screen.getByRole("searchbox", { name: "Search" });
    expect(search).toHaveFocus();

    await user.keyboard("carol");
    const names = () => within(list).queryAllByRole("treeitem").map((r) => r.getAttribute("aria-label"));
    expect(names()).toEqual(["#18 Login revamp", "#19 Login form"]); // #18 only as context
    expect(screen.getByText("all 1/4")).toBeInTheDocument();

    await user.clear(search);
    await user.keyboard("todo");
    expect(names()).toEqual(["#5 Rate limit search"]);
    await user.clear(search);
    await user.keyboard("acme/web#3");
    expect(names()).toEqual(["#30 Dark mode"]);

    await user.keyboard("{Enter}");
    expect(within(list).getByRole("treeitem", { name: /Dark mode/ })).toHaveFocus();

    await user.keyboard("{Meta>}2{/Meta}"); // the search holds across Tabs, as in the TUI
    expect(await screen.findByText("No pull requests")).toBeInTheDocument();
    await user.click(screen.getByRole("searchbox", { name: "Search" }));
    await user.clear(screen.getByRole("searchbox", { name: "Search" }));
    await user.keyboard("rotate");
    expect(screen.getAllByRole("option").map((o) => o.getAttribute("aria-label"))).toEqual(["#50 Rotate session keys"]);

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("searchbox")).not.toBeInTheDocument();
    expect(screen.getAllByRole("option")).toHaveLength(2);
  });

  it("moves the focus between the Panes with F6 and Shift-F6, enter, and escape", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    const list = await screen.findByRole("tree", { name: "Issues" });
    const project = screen.getByRole("treeitem", { name: "Roadmap" });
    const detail = screen.getByRole("complementary", { name: "Detail" });

    await user.keyboard("{F6}");
    expect(project).toHaveFocus();
    await user.keyboard("{F6}");
    expect(within(list).getByRole("treeitem", { name: /Login revamp/ })).toHaveFocus();
    await user.keyboard("j{Enter}");
    expect(detail).toHaveFocus();
    expect(await within(detail).findByRole("feed", { name: "Conversation" })).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(within(list).getByRole("treeitem", { name: /Login form/ })).toHaveFocus();
    await user.keyboard("{F6}");
    expect(detail).toHaveFocus();
    await user.keyboard("{F6}");
    expect(project).toHaveFocus();
    await user.keyboard("{Shift>}{F6}{/Shift}");
    expect(detail).toHaveFocus();
  });

  it("reaches any pinned project, item, and action from the ⌘K command palette", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    await screen.findByRole("tree", { name: "Issues" });

    await user.keyboard("{Meta>}k{/Meta}");
    const palette = screen.getByRole("dialog", { name: "Command palette" });
    const input = within(palette).getByRole("combobox", { name: "Command" });
    expect(input).toHaveFocus();
    expect(await within(palette).findByRole("option", { name: /^Side project, Project/ })).toBeInTheDocument();
    expect(await within(palette).findByRole("option", { name: /^#5 Rate limit search, Issue/ })).toBeInTheDocument();
    expect(within(palette).getByRole("option", { name: "Refresh, Action, ⌘R" })).toBeInTheDocument();

    // An item of another pinned project: its project is selected, its Tab shown, and it is opened.
    await user.keyboard("readme");
    expect(within(palette).getAllByRole("option")).toHaveLength(1);
    expect(input).toHaveAttribute("aria-activedescendant", within(palette).getByRole("option").id);
    await user.keyboard("{Enter}");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent("Side project");
    await waitFor(() => expect(api.Conversation).toHaveBeenLastCalledWith({ kind: "project", ref: "alice-labs/3" }, "alice-labs/a#1"));

    // A pull request: the PRs Tab.
    await user.keyboard("{Meta>}k{/Meta}");
    await user.keyboard("rotate");
    await user.keyboard("{Enter}");
    expect(await screen.findByRole("tab", { name: "PRs", selected: true })).toBeInTheDocument();
    expect(await screen.findByRole("option", { name: /Rotate session keys/, selected: true })).toBeInTheDocument();
    expect(api.Conversation).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#50");

    // An action on the open pull request, as on an issue.
    await user.keyboard("{Meta>}k{/Meta}");
    await user.keyboard("status todo{Enter}");
    await waitFor(() => expect(api.SetStatus).toHaveBeenCalledWith("acme/12", "acme/web#50", "Todo"));

    // An action on the open issue.
    await user.keyboard("{Meta>}1{/Meta}");
    await user.click(await screen.findByRole("treeitem", { name: /Dark mode/ }));
    await user.keyboard("{Meta>}k{/Meta}");
    await user.keyboard("status done");
    await user.keyboard("{ArrowDown}{ArrowUp}{Enter}");
    await waitFor(() => expect(api.SetStatus).toHaveBeenCalledWith("acme/12", "acme/web#30", "Done"));

    // An item the mine scope hides: the scope becomes All, so the list shows it selected.
    await user.click(screen.getByRole("radio", { name: "Mine" }));
    await user.keyboard("{Meta>}k{/Meta}");
    await user.keyboard("login form{Enter}");
    expect(await screen.findByRole("treeitem", { name: /Login form/, selected: true })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "All" })).toBeChecked();

    // Escape closes it and gives the focus back.
    const row = screen.getByRole("treeitem", { name: /Dark mode/ });
    row.focus();
    await user.keyboard("{Meta>}k{/Meta}{Escape}");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(row).toHaveFocus();
  });
});
