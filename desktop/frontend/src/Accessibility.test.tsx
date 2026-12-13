import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { Conversation, IssueList, IssueRow, Message, PinnedProject, TodayList, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "", profile: "work",
  repos: [{ repo: "acme/api", items: 1 }, { repo: "acme/web", items: 2 }],
};
const platform: PinnedProject = { ref: "acme/14", owner: "acme", number: 14, title: "Platform", url: "", profile: "work", repos: [] };
const side: PinnedProject = { ref: "alice-labs/3", owner: "alice-labs", number: 3, title: "Side project", url: "", profile: "personal", repos: [] };
const sidebar: ScriptedSidebar = { onboarding: null, all: true, projects: [roadmap, platform, side] };

function issue(ref: string, title: string, fields: Partial<IssueRow> = {}): IssueRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: "", state: "open", status: "", statusGroup: "", assignees: [], labels: [], parent: "",
    subIssues: null, depth: 0, up: -1, children: false, updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

const issues = (source: Source, repo: string, all: boolean): IssueList => {
  const rows = [
    issue("acme/web#18", "Login revamp", { children: true, subIssues: { completed: 0, total: 1 } }),
    issue("acme/web#19", "Login form", { depth: 1, up: 0, parent: "acme/web#18" }),
    issue("acme/api#5", "Rate limit search"),
  ];
  return { source, repo, all, shown: 3, total: 3, rows, cut: "", statusFields: {}, repositories: [] };
};

const today = (_project: string, repo: string, all: boolean): TodayList => ({
  since: "Fri Jan 2", repo, all, shown: 2, total: 2, notice: "",
  groups: [
    { id: "in_progress", title: "In progress", rows: [
      { ref: "acme/web#18", kind: "issue", repo: "acme/web", number: 18, title: "Login revamp", url: "", state: "open",
        project: "acme/12", marker: "In Progress", parent: "", checks: "", status: "In Progress", assignees: [] },
    ] },
    { id: "up_next", title: "Up next", rows: [
      { ref: "acme/api#5", kind: "issue", repo: "acme/api", number: 5, title: "Rate limit search", url: "", state: "open",
        project: "acme/12", marker: "Todo", parent: "", checks: "", status: "Todo", assignees: [] },
    ] },
    { id: "done", title: "Done since Friday", rows: [] },
  ],
});

const message = (id: string, author: string): Message => ({
  id, author, association: "", createdAt: "", edited: false, bodyHTML: `<p>${id}</p>`, url: "", hidden: false, hiddenLabel: "",
  reactions: "", review: "", reviewThreads: [],
});
const conversation = async (_: Source, ref: string): Promise<Conversation> => ({
  ref, title: "Login revamp", url: "", pullRequests: [], description: message("D", "alice"),
  entries: [message("C1", "bob"), message("C2", "carol")],
});

const app = () => fakeApi([sidebar], issues, today, conversation);

/** The elements of within that are in the Tab order. */
const tabStops = (within: HTMLElement, role: string) =>
  Array.from(within.querySelectorAll<HTMLElement>(`[role=${role}]`)).filter((e) => e.tabIndex === 0);

describe("Accessibility", () => {
  it("names the Panes as landmarks", async () => {
    render(<App api={app()} />);
    await screen.findByRole("tree", { name: "Issues" });

    expect(screen.getByRole("navigation", { name: "Sidebar" })).toBeInTheDocument();
    expect(screen.getByRole("main", { name: "List" })).toBeInTheDocument();
    expect(screen.getByRole("complementary", { name: "Detail" })).toBeInTheDocument();
  });

  it("makes the sidebar a tree of owners over their projects, one Tab stop, moved with the arrows", async () => {
    const user = userEvent.setup();
    const api = app();
    render(<App api={api} />);
    const tree = await screen.findByRole("tree", { name: "My work, projects, and repositories" });

    const acme = within(tree).getByRole("treeitem", { name: "acme" });
    expect(acme).toHaveAttribute("aria-expanded", "true");
    expect(within(acme).getAllByRole("treeitem", { name: /^(Roadmap|Platform)$/ })).toHaveLength(2);
    const roadmapItem = within(tree).getByRole("treeitem", { name: "Roadmap" });
    await waitFor(() => expect(roadmapItem).toHaveAttribute("aria-expanded", "true"));
    expect(tabStops(tree, "treeitem")).toEqual([roadmapItem]);
    expect(within(tree).getByRole("button", { name: "Collapse Roadmap" })).toHaveAttribute("tabindex", "-1");

    roadmapItem.focus();
    await user.keyboard("{ArrowDown}");
    expect(within(tree).getByRole("treeitem", { name: "api 1" })).toHaveFocus();
    await user.keyboard("{ArrowLeft}"); // to the project
    expect(roadmapItem).toHaveFocus();
    await user.keyboard("{ArrowLeft}"); // fold it
    expect(roadmapItem).toHaveAttribute("aria-expanded", "false");
    await user.keyboard("{ArrowRight}");
    expect(roadmapItem).toHaveAttribute("aria-expanded", "true");
    await user.keyboard("{End}");
    const sideItem = within(tree).getByRole("treeitem", { name: "Side project" });
    expect(sideItem).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(sideItem).toHaveAttribute("aria-selected", "true");
    expect(api.Issues).toHaveBeenLastCalledWith({ kind: "project", ref: "alice-labs/3" }, "", true);
    await user.keyboard("{ArrowLeft}"); // out to its owner
    expect(within(tree).getByRole("treeitem", { name: "alice-labs" })).toHaveFocus();
    await user.keyboard("{Home}");
    expect(within(tree).getByRole("treeitem", { name: "My work" })).toHaveFocus();
    await user.keyboard("jj"); // the Projects section, then its first owner
    expect(acme).toHaveFocus();
    await user.keyboard("{Enter}"); // an owner is not selectable
    expect(sideItem).toHaveAttribute("aria-selected", "true");
    await user.keyboard("jjjj "); // Roadmap, api, web, Platform
    expect(within(tree).getByRole("treeitem", { name: "Platform" })).toHaveAttribute("aria-selected", "true");
  });

  it("makes the Tabs a tablist with one Tab stop, moved and selected with the arrows", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    await screen.findByRole("tree", { name: "Issues" });
    const tabs = screen.getByRole("tablist", { name: "Tabs" });
    const issuesTab = within(tabs).getByRole("tab", { name: "Issues" });

    expect(tabStops(tabs, "tab")).toEqual([issuesTab]);
    expect(screen.getByRole("tabpanel", { name: "Issues" })).toBeInTheDocument();
    issuesTab.focus();
    await user.keyboard("{ArrowRight}");
    expect(within(tabs).getByRole("tab", { name: "PRs", selected: true })).toHaveFocus();
    await user.keyboard("{ArrowLeft}{ArrowLeft}");
    expect(within(tabs).getByRole("tab", { name: "Today", selected: true })).toHaveFocus();
    expect(screen.getByRole("tabpanel", { name: "Today" })).toBeInTheDocument();
    expect(tabStops(tabs, "tab")).toEqual([within(tabs).getByRole("tab", { name: "Today" })]);
  });

  it("makes the Issues a tree with levels and one Tab stop, its fold buttons out of the Tab order", async () => {
    render(<App api={app()} />);
    const tree = await screen.findByRole("tree", { name: "Issues" });

    const parent = within(tree).getByRole("treeitem", { name: "#18 Login revamp" });
    expect(parent).toHaveAttribute("aria-level", "1");
    expect(parent).toHaveAttribute("aria-expanded", "true");
    expect(within(tree).getByRole("treeitem", { name: "#19 Login form" })).toHaveAttribute("aria-level", "2");
    expect(tabStops(tree, "treeitem")).toEqual([parent]);
    expect(within(tree).getByRole("button", { name: "Collapse #18" })).toHaveAttribute("tabindex", "-1");
  });

  it("makes Today's rows lists the keyboard moves through", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    await screen.findByRole("tree", { name: "Issues" });
    await user.keyboard("{Meta>}3{/Meta}");

    const progress = await screen.findByRole("list", { name: "In progress (1)" });
    const first = within(progress).getByRole("listitem", { name: "acme/web#18 Login revamp" });
    expect(first).toHaveAttribute("tabindex", "0");
    first.focus();
    await user.keyboard("j");
    expect(within(screen.getByRole("list", { name: "Up next (1)" })).getByRole("listitem")).toHaveFocus();
  });

  it("makes the conversation a feed of articles, set in order, moved through with page down and up", async () => {
    const user = userEvent.setup();
    render(<App api={app()} />);
    await user.click(await screen.findByRole("treeitem", { name: "#18 Login revamp" }));

    const feed = await screen.findByRole("feed", { name: "Conversation" });
    const articles = within(feed).getAllByRole("article");
    expect(articles.map((a) => a.getAttribute("aria-label"))).toEqual(["alice", "bob", "carol"]);
    expect(articles.map((a) => [a.getAttribute("aria-posinset"), a.getAttribute("aria-setsize")])).toEqual([
      ["1", "3"], ["2", "3"], ["3", "3"],
    ]);
    expect(feed).toHaveAttribute("aria-busy", "false");

    await user.keyboard("{Enter}");
    expect(screen.getByRole("complementary", { name: "Detail" })).toHaveFocus();
    await user.keyboard("{PageDown}");
    expect(articles[0]).toHaveFocus();
    await user.keyboard("{PageDown}{PageDown}");
    expect(articles[2]).toHaveFocus();
    await user.keyboard("{PageUp}");
    expect(articles[1]).toHaveFocus();
  });
});
