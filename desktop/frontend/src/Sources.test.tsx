import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { IssueList, IssueRow, PinnedProject, PinnedRepository, PullList, PullRow, Source } from "./api";
import { myWork, projectSource, repoSource } from "./sources";

const roadmap: PinnedProject = { ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "", profile: "work", repos: [] };
const apiRepo: PinnedRepository = { repo: "acme/api", owner: "acme", name: "api", profile: "work" };
const tools: PinnedRepository = { repo: "bob/tools", owner: "bob", name: "tools", profile: "work" };
const pinned: ScriptedSidebar = { onboarding: null, all: false, projects: [roadmap], repos: [apiRepo, tools] };
const nothingPinned: ScriptedSidebar = { onboarding: null, all: false, projects: [] };
const statusFields = {
  "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } },
};

function issue(ref: string, title: string, fields: Partial<IssueRow> = {}): IssueRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/issues/${number}`, state: "open", project: "", profile: "",
    status: "", statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1, children: false, updatedAt: "",
    ...fields,
  };
}

function pull(ref: string, title: string, fields: Partial<PullRow> = {}): PullRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/pull/${number}`, state: "open", review: "", checks: "",
    project: "", profile: "", status: "", statusGroup: "", inProject: false, assignees: [], labels: [], updatedAt: "", ...fields,
  };
}

// Each Source's issues as the service serves them: My work's flat, with the profile each is read as; a pinned
// repository's cut, an item also in the pinned project acme/12 showing its Status there.
function issues(source: Source, repo: string, all: boolean): IssueList {
  const list = { source, repo, all, cut: "", statusFields, repositories: [] as string[] };
  if (source.kind === "my-work") {
    const rows = [
      issue("oss/tool#3", "Flaky test", { profile: "personal" }),
      issue("acme/web#18", "Fix login", { project: "acme/12", profile: "work", status: "In Progress", statusGroup: "in_progress" }),
    ];
    return { ...list, all: false, shown: 2, total: 2, rows };
  }
  if (source.kind === "repo") {
    const rows = [
      issue("acme/api#5", "Rate limit search", { project: "acme/12", status: "Todo", statusGroup: "up_next" }),
      issue("acme/api#41", "Document the API"),
    ];
    return { ...list, shown: 2, total: 2, rows, cut: "100 of 1.2k", repositories: [source.ref] };
  }
  return { ...list, shown: 0, total: 0, rows: [], repositories: ["acme/web"] };
}

function pulls(source: Source, repo: string, all: boolean): PullList {
  const rows = source.kind === "my-work" ? [pull("oss/tool#8", "Upstream fix", { profile: "personal" })] : [];
  return { source, repo, all: source.kind === "my-work" ? false : all, shown: rows.length, total: rows.length, rows, cut: "", statusFields };
}

const app = (sidebar: ScriptedSidebar = pinned) => fakeApi([sidebar], issues, undefined, undefined, pulls);
const tree = () => screen.findByRole("tree", { name: "My work, projects, and repositories" });

describe("sidebar sources", () => {
  it("lists My work, then the pinned projects, then the pinned repositories under their owners", async () => {
    render(<App api={app()} />);

    const items = within(await tree()).getAllByRole("treeitem").map((i) => i.getAttribute("aria-label"));
    expect(items).toEqual(["My work", "Projects", "acme", "Roadmap", "Repositories", "acme", "api", "bob", "tools"]);
    expect(screen.getByRole("treeitem", { name: "api" })).toHaveTextContent("work");
  });

  it("opens on My work with nothing pinned, the pin hint inside Projects", async () => {
    const api = app(nothingPinned);
    render(<App api={api} />);

    expect(await screen.findByRole("treeitem", { name: "My work" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("My work");
    expect(within(screen.getByRole("treeitem", { name: "Projects" })).getByText("No pinned projects.")).toBeInTheDocument();
    expect(screen.queryByRole("treeitem", { name: "Repositories" })).not.toBeInTheDocument();
    expect(api.Issues).toHaveBeenCalledWith(myWork, "", false);
    expect(await screen.findByRole("treeitem", { name: "#3 Flaky test" })).toHaveTextContent("personal");
    expect(screen.queryByRole("button", { name: "New issue" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Link repositories" })).not.toBeInTheDocument();
  });

  it("moves across the three sections with the keyboard and selects a pinned repository or My work", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    const sidebar = await tree();
    const roadmapItem = within(sidebar).getByRole("treeitem", { name: "Roadmap" });
    expect(roadmapItem).toHaveAttribute("tabindex", "0");

    roadmapItem.focus();
    await user.keyboard("{End}");
    const toolsItem = within(sidebar).getByRole("treeitem", { name: "tools" });
    expect(toolsItem).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(toolsItem).toHaveAttribute("aria-selected", "true");
    expect(api.Issues).toHaveBeenLastCalledWith(repoSource("bob/tools"), "", false);
    await user.keyboard("h");
    expect(within(sidebar).getByRole("treeitem", { name: "bob" })).toHaveFocus();
    await user.keyboard("h");
    expect(within(sidebar).getByRole("treeitem", { name: "Repositories" })).toHaveFocus();
    await user.keyboard("{Home} ");
    expect(within(sidebar).getByRole("treeitem", { name: "My work" })).toHaveAttribute("aria-selected", "true");
    expect(api.Issues).toHaveBeenLastCalledWith(myWork, "", false);
  });

  it("keeps My work's Issues and PRs in the mine scope, and Today in either", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    await user.click(await screen.findByRole("treeitem", { name: "My work" }));

    expect(screen.getByRole("radio", { name: "All" })).toBeDisabled();
    await user.click(screen.getByRole("tab", { name: "PRs" }));
    expect(await screen.findByRole("option", { name: "#8 Upstream fix" })).toHaveTextContent("personal");
    expect(screen.getByRole("radio", { name: "All" })).toBeDisabled();
    await user.click(screen.getByRole("tab", { name: "Today" }));
    expect(screen.getByRole("radio", { name: "All" })).toBeEnabled();
  });

  it("answers L outside a pinned project as the TUI does, without opening the link picker", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    await user.click(await screen.findByRole("treeitem", { name: "api" }));
    await user.click(await screen.findByRole("treeitem", { name: "#41 Document the API" }));

    await user.keyboard("L");

    expect(screen.getByRole("status", { name: "Last write" })).toHaveTextContent("Select a project first");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("remembers My work or a pinned repository as the selection", async () => {
    const user = userEvent.setup();
    const api = app();
    api.UIState.mockResolvedValue({ source: repoSource("acme/api"), tab: "", panes: {} });
    render(<App api={api} />);

    expect(await screen.findByRole("treeitem", { name: "api" })).toHaveAttribute("aria-selected", "true");
    await user.click(screen.getByRole("treeitem", { name: "My work" }));

    expect(api.SaveUIState).toHaveBeenLastCalledWith({ source: myWork, tab: "", panes: {} });
  });

  it("says why a pinned repository or a My work search could not be read", async () => {
    const failed: ScriptedSidebar = {
      ...pinned,
      repos: [{ ...apiRepo, error: "load acme/api: boom", problem: { kind: "other", message: "MoonLink could not read acme/api." } }, tools],
      myWorkProblems: [{ kind: "other", message: "MoonLink could not read the My work of profile work." }],
    };
    render(<App api={app(failed)} />);

    expect(await screen.findByRole("treeitem", { name: "api" })).toHaveTextContent("load acme/api: boom");
    expect(screen.getByText(/MoonLink could not read acme\/api\. \(and 1 more\)/)).toBeInTheDocument();
  });
});

describe("a pinned repository", () => {
  it("says how many of its open issues it lists, and offers no project link", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    await user.click(await screen.findByRole("treeitem", { name: "api" }));

    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent("acme/api · 100 of 1.2k");
    expect(screen.getByText("Pinned repository · read as work")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Link repositories" })).not.toBeInTheDocument();
  });

  it("shows an item outside every project as such, and changes the Status of one in a pinned project there", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    await user.click(await screen.findByRole("treeitem", { name: "api" }));
    await user.click(await screen.findByRole("treeitem", { name: "#41 Document the API" }));
    const pane = screen.getByRole("complementary", { name: "Detail" });

    expect(await within(pane).findByRole("group", { name: "Status" })).toHaveTextContent("not in project");
    expect(within(pane).getByRole("group", { name: "Project" })).toHaveTextContent("—");
    expect(within(pane).queryByRole("combobox", { name: "Status" })).not.toBeInTheDocument();
    await user.click(within(pane).getByRole("button", { name: "Assign me" }));
    expect(api.Assign).toHaveBeenCalledWith(repoSource("acme/api"), "acme/api#41");
    expect(api.Detail).toHaveBeenCalledWith(repoSource("acme/api"), "acme/api#41");

    await user.click(screen.getByRole("treeitem", { name: "#5 Rate limit search" }));
    await user.selectOptions(await within(pane).findByRole("combobox", { name: "Status" }), "Done");
    expect(api.SetStatus).toHaveBeenCalledWith("acme/12", "acme/api#5", "Done");
  });

  it("creates an issue in the repository itself, without a Status", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    await user.click(await screen.findByRole("treeitem", { name: "api" }));
    await user.click(await screen.findByRole("button", { name: "New issue" }));
    const form = within(screen.getByRole("form", { name: "New issue · acme/api" }));

    expect(form.getByRole("combobox", { name: "Repository" })).toBeDisabled();
    expect(form.getByRole("combobox", { name: "Repository" })).toHaveValue("acme/api");
    expect(form.queryByRole("combobox", { name: "Status" })).not.toBeInTheDocument();
    await user.type(form.getByRole("textbox", { name: "Title" }), "Export CSV");
    await user.click(form.getByRole("button", { name: "Create" }));

    await waitFor(() => expect(api.CreateIssue).toHaveBeenCalledWith(repoSource("acme/api"),
      { repo: "acme/api", title: "Export CSV", body: "", status: "" }));
    expect(api.CreateIssue).not.toHaveBeenCalledWith(projectSource("acme/12"), expect.anything());
  });
});
