import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { IssueList, IssueRow, PinnedProject, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [{ repo: "acme/api", items: 4 }, { repo: "acme/web", items: 5 }],
};
const sideProject: PinnedProject = {
  ref: "alice-labs/3", owner: "alice-labs", number: 3, title: "Side project",
  url: "https://github.com/orgs/alice-labs/projects/3", profile: "personal", repos: [],
};
const sidebar = (all = false): ScriptedSidebar => ({ onboarding: null, all, projects: [roadmap, sideProject] });

function row(ref: string, fields: Partial<IssueRow> = {}): IssueRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title: "", url: `https://github.com/${repo}/issues/${number}`, state: "open",
    status: "", statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1, children: false,
    updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

// The issues of the Roadmap, as internal/desktop's Issues serves them: a
// parent over a sub-issue over another, and an issue whose parent is
// outside the project.
function roadmapIssues(source: Source, repo: string, all: boolean): IssueList {
  const rows = [
    row("acme/web#18", { title: "Login revamp", status: "In Progress", statusGroup: "in_progress",
      assignees: ["alice", "carol"], subIssues: { completed: 1, total: 3 }, children: true }),
    row("acme/web#19", { title: "Login form", state: "closed", status: "Done", statusGroup: "done",
      parent: "acme/web#18", subIssues: { completed: 1, total: 1 }, depth: 1, up: 0, children: true }),
    row("acme/web#20", { title: "Validate the login form", parent: "acme/web#19", depth: 2, up: 1 }),
    row("acme/api#5", { title: "Rate limit search", status: "Todo", statusGroup: "up_next", assignees: ["bob"] }),
    row("acme/web#30", { title: "Dark mode", parent: "acme/design#1" }),
  ].filter((r) => !repo || r.repo === repo);
  return { source, repo, all, shown: all ? rows.length : 2, total: rows.length, rows: all ? rows : rows.slice(0, 2),
    cut: "", statusFields: {}, repositories: [] };
}

describe("Issues tab", () => {
  it("lists the selected project's issues with their Status and assignees, in the configured scope", async () => {
    const api = fakeApi([sidebar(true)], roadmapIssues);
    render(<App api={api} />);

    const list = await screen.findByRole("tree", { name: "Issues" });
    const login = within(list).getByRole("treeitem", { name: /Login revamp/ });
    expect(login).toHaveTextContent("#18");
    expect(login).toHaveTextContent("In Progress");
    expect(login).toHaveTextContent("alice, carol");
    expect(within(list).getByRole("treeitem", { name: /Rate limit search/ })).toHaveTextContent("Todo");
    expect(api.Issues).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "", true);
    expect(screen.getByRole("tab", { name: "Issues", selected: true })).toBeInTheDocument();
    expect(screen.getByText("all 5/5")).toBeInTheDocument();
  });

  it("shows each Label in the Labels column as a dot in its color, and names them to screen readers", async () => {
    const labelled = (source: Source, repo: string, all: boolean) => {
      const list = roadmapIssues(source, repo, all);
      list.rows![0] = { ...list.rows![0], labels: [{ name: "bug", color: "d73a4a" }, { name: "enhancement", color: "a2eeef" }] };
      return list;
    };
    render(<App api={fakeApi([sidebar(true)], labelled)} />);

    const login = await screen.findByRole("treeitem", { name: "#18 Login revamp, labels: bug, enhancement" });
    const dot = (name: string) => within(login).getByText(name).closest(".lab")!.querySelector(".dot");
    expect(dot("bug")).toHaveStyle({ background: "#d73a4a" });
    expect(dot("enhancement")).toHaveStyle({ background: "#a2eeef" });
    expect(login.querySelector(".labels-col")).toHaveAttribute("title", "bug, enhancement");
    expect(screen.getByRole("treeitem", { name: "#5 Rate limit search" })).toBeInTheDocument();
  });

  it("keeps the issues with a Label whose name the search contains, ignoring case", async () => {
    const user = userEvent.setup();
    const labelled = (source: Source, repo: string, all: boolean) => {
      const list = roadmapIssues(source, repo, all);
      list.rows![3] = { ...list.rows![3], labels: [{ name: "Performance", color: "fbca04" }] };
      return list;
    };
    render(<App api={fakeApi([sidebar(true)], labelled)} />);
    const list = await screen.findByRole("tree", { name: "Issues" });

    await user.keyboard("{Meta>}f{/Meta}");
    await user.keyboard("perf");

    expect(within(list).getAllByRole("treeitem").map((r) => r.getAttribute("aria-label")))
      .toEqual(["#5 Rate limit search, labels: Performance"]);
  });

  it("nests sub-issues under their parent with its sub-issue progress, and folds the parent", async () => {
    const user = userEvent.setup();
    render(<App api={fakeApi([sidebar(true)], roadmapIssues)} />);

    const parent = await screen.findByRole("treeitem", { name: /Login revamp/ });
    expect(parent).toHaveAttribute("aria-level", "1");
    expect(parent).toHaveAttribute("aria-expanded", "true");
    expect(parent).toHaveTextContent("1/3");
    expect(screen.getByRole("treeitem", { name: /Validate the login form/ })).toHaveAttribute("aria-level", "3");
    expect(screen.getByRole("treeitem", { name: /Dark mode/ })).toHaveTextContent("↳ #1");

    await user.click(within(parent).getByRole("button", { name: "Collapse #18" }));

    expect(parent).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("treeitem", { name: /Login form/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("treeitem", { name: /Validate the login form/ })).not.toBeInTheDocument();

    await user.click(within(parent).getByRole("button", { name: "Expand #18" }));

    expect(screen.getByRole("treeitem", { name: /Validate the login form/ })).toBeInTheDocument();
  });

  it("narrows the list to a project repository chosen in the sidebar, and back to the project", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar(true)], roadmapIssues);
    render(<App api={api} />);

    const project = await screen.findByRole("treeitem", { name: "Roadmap" });
    await waitFor(() => expect(project).toHaveAttribute("aria-expanded", "true"));
    await user.click(within(project).getByRole("treeitem", { name: /web/ }));

    expect(api.Issues).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "acme/web", true);
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent("Roadmap › acme/web");
    expect(screen.queryByRole("treeitem", { name: /Rate limit search/ })).not.toBeInTheDocument();
    expect(within(project).getByRole("treeitem", { name: /web/ })).toHaveAttribute("aria-selected", "true");

    await user.click(screen.getByText("Roadmap", { selector: ".project-title" }));

    expect(api.Issues).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "", true);
    expect(await screen.findByRole("treeitem", { name: /Rate limit search/ })).toBeInTheDocument();
  });

  it("folds a project over its project repositories; only the selected one starts unfolded", async () => {
    const user = userEvent.setup();
    const other = { ...sideProject, repos: [{ repo: "alice-labs/a", items: 1 }, { repo: "alice-labs/b", items: 2 }] };
    render(<App api={fakeApi([{ onboarding: null, all: true, projects: [roadmap, other] }], roadmapIssues)} />);

    const side = await screen.findByRole("treeitem", { name: "Side project" });
    expect(side).toHaveAttribute("aria-expanded", "false");
    expect(within(side).queryByRole("treeitem")).not.toBeInTheDocument();

    await user.click(within(side).getByRole("button", { name: "Expand Side project" }));

    expect(side).toHaveAttribute("aria-expanded", "true");
    expect(within(side).getByRole("treeitem", { name: "b 2" })).toBeInTheDocument();
    expect(screen.getByRole("treeitem", { name: "Roadmap" })).toHaveAttribute("aria-selected", "true");
  });

  it("applies a scope change from the sidebar to the list", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar(false)], roadmapIssues);
    render(<App api={api} />);

    const scope = await screen.findByRole("radiogroup", { name: "Scope" });
    expect(within(scope).getByRole("radio", { name: "Mine" })).toBeChecked();
    expect(await screen.findByText("mine 2/5")).toBeInTheDocument();
    expect(screen.queryByRole("treeitem", { name: /Rate limit search/ })).not.toBeInTheDocument();

    await user.click(within(scope).getByRole("radio", { name: "All" }));

    expect(api.Issues).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "", true);
    expect(await screen.findByRole("treeitem", { name: /Rate limit search/ })).toBeInTheDocument();
    expect(screen.getByText("all 5/5")).toBeInTheDocument();
  });

  it("says when the mine scope hides every issue, and shows them all on request", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar(false)], (source, repo, all) =>
      all ? roadmapIssues(source, repo, all) : { source, repo, all, shown: 0, total: 5, rows: [], cut: "", statusFields: {}, repositories: [] });
    render(<App api={api} />);

    expect(await screen.findByText("None of the 5 issues are yours.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show all" }));

    expect(await screen.findByRole("treeitem", { name: /Rate limit search/ })).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "All" })).toBeChecked();
  });

  it("says when a project has no issues", async () => {
    render(<App api={fakeApi([sidebar(true)])} />);

    expect(await screen.findByText("No issues")).toBeInTheDocument();
  });

  it("reports issues that could not be loaded", async () => {
    const api = fakeApi([sidebar(true)]);
    api.Issues.mockRejectedValue(new Error("project acme/12 has not been read yet"));
    render(<App api={api} />);

    expect(await screen.findByRole("alert")).toHaveTextContent("has not been read yet");
  });
});
