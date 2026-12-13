import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { PinnedProject, TodayList, TodayRow } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [{ repo: "acme/api", items: 4 }, { repo: "acme/web", items: 2 }],
};
const reading: PinnedProject = {
  ref: "alice/4", owner: "alice", number: 4, title: "Reading list", url: "", profile: "work", repos: [],
};
const sidebar = (all = false, ...extra: PinnedProject[]): ScriptedSidebar => ({
  onboarding: null, all, projects: [roadmap, reading, ...extra],
});

function row(ref: string, project: string, marker: string, fields: Partial<TodayRow> = {}): TodayRow {
  const [repo, number] = ref.split("#");
  return {
    ref, kind: "issue", repo, number: Number(number), title: "", url: `https://github.com/${repo}/issues/${number}`,
    state: "open", project, marker, parent: "", checks: "", status: "", assignees: [], ...fields,
  };
}

// The Today summary of the TUI's TestTodayTabGroupsMyItemsAcrossPinnedProjects,
// as internal/desktop's Today serves it on Monday 2026-01-05.
function monday(project: string, repo: string, all: boolean): TodayList {
  return {
    since: "Fri Jan 2", repo, all, shown: 5, total: 6, notice: "",
    groups: [
      { id: "in_progress", title: "In progress", rows: [
        row("acme/web#18", "acme/12", "In Progress", { title: "Fix login" }),
        row("alice/notes#7", "alice/4", "Cooking", { title: "Read DDIA" }),
      ] },
      { id: "up_next", title: "Up next", rows: [
        row("acme/api#5", "acme/12", "Todo", { title: "Rate limit search", parent: "acme/api#1" }),
      ] },
      { id: "done", title: "Done since Friday", rows: [
        row("acme/api#2", "acme/12", "done", { title: "Login audit log", state: "closed" }),
        row("acme/api#19", "acme/12", "merged", { title: "Cache search results", kind: "pull_request", state: "merged" }),
      ] },
    ],
  };
}

function empty(project: string, repo: string, all: boolean, total = 0): TodayList {
  return {
    since: "Fri Jan 2", repo, all, shown: 0, total, notice: "",
    groups: [
      { id: "in_progress", title: "In progress", rows: [] },
      { id: "up_next", title: "Up next", rows: [] },
      { id: "done", title: "Done since Friday", rows: [] },
    ],
  };
}

async function openToday(api: ReturnType<typeof fakeApi>) {
  const user = userEvent.setup();
  render(<App api={api} />);
  await user.click(await screen.findByRole("tab", { name: "Today" }));
  return user;
}

/** The rows' text of the group headed name, in order. */
function group(name: RegExp) {
  return within(screen.getByRole("list", { name })).getAllByRole("listitem");
}

describe("Today tab", () => {
  it("groups today's items across pinned projects as the TUI does", async () => {
    const api = fakeApi([sidebar()], undefined, monday);
    await openToday(api);

    expect(await screen.findByRole("heading", { name: "Today · since Fri Jan 2" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Today", selected: true })).toBeInTheDocument();
    expect(screen.getByText("mine 5/6")).toBeInTheDocument();
    expect(api.Today).toHaveBeenLastCalledWith("acme/12", "", false);

    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
      "In progress (2)", "Up next (1)", "Done since Friday (2)",
    ]);
    const inProgress = group(/In progress/);
    expect(inProgress.map((r) => r.getAttribute("aria-label"))).toEqual(["acme/web#18 Fix login", "alice/notes#7 Read DDIA"]);
    expect(inProgress[0]).toHaveTextContent("acme/12");
    expect(inProgress[0]).toHaveTextContent("In Progress");
    expect(inProgress[1]).toHaveTextContent("alice/4");
    expect(inProgress[1]).toHaveTextContent("Cooking");
    expect(group(/Up next/)[0]).toHaveTextContent("↳ #1");
    const done = group(/Done since Friday/);
    expect(done[0]).toHaveTextContent("done");
    expect(done[1]).toHaveTextContent("merged");
  });

  it("lists My work items, which belong to no pinned project, beside the projects' rows", async () => {
    const withMyWork = (p: string, r: string, all: boolean): TodayList => {
      const l = monday(p, r, all);
      l.groups = (l.groups ?? []).map((g) => g.id !== "up_next" ? g : { ...g, rows: [...(g.rows ?? []),
        row("oss/tool#8", "", "requested", { title: "Upstream fix", kind: "pull_request" })] });
      return l;
    };
    await openToday(fakeApi([sidebar()], undefined, withMyWork));

    const upNext = await screen.findAllByRole("listitem", { name: /^acme\/api#5|^oss\/tool#8/ });
    expect(upNext.map((r) => r.getAttribute("aria-label"))).toEqual(["acme/api#5 Rate limit search", "oss/tool#8 Upstream fix"]);
    expect(upNext[0]).toHaveTextContent("acme/12");
    expect(upNext[1]).not.toHaveTextContent("acme/12");
    expect(upNext[1]).toHaveTextContent("requested");
  });

  it("shows a pull request's checks cell in its color, and none on an issue", async () => {
    const checked = (p: string, r: string, all: boolean): TodayList => {
      const l = monday(p, r, all);
      l.groups![0].rows = [...(l.groups![0].rows ?? []),
        row("acme/web#21", "acme/12", "In Progress", { title: "Fix login redirect", kind: "pull_request", checks: "failing" })];
      return l;
    };
    await openToday(fakeApi([sidebar()], undefined, checked));

    const pr = await screen.findByRole("listitem", { name: "acme/web#21 Fix login redirect" });
    expect(within(pr).getByText("failing")).toHaveClass("checks", "checks-failing");
    const issue = screen.getByRole("listitem", { name: "acme/web#18 Fix login" });
    expect(issue).not.toHaveTextContent(/passing|pending|failing|conflict/);
  });

  it("hides the project column when every row shares it", async () => {
    const one = (p: string, r: string, all: boolean): TodayList => {
      const l = monday(p, r, all);
      l.groups = (l.groups ?? []).map((g) => ({ ...g, rows: (g.rows ?? []).filter((x) => x.project === "acme/12") }));
      return l;
    };
    await openToday(fakeApi([sidebar()], undefined, one));

    const rows = await screen.findAllByRole("listitem");
    expect(rows[0]).not.toHaveTextContent("acme/12");
  });

  it("follows the scope and the current project's narrowing", async () => {
    const api = fakeApi([sidebar()], undefined, monday);
    const user = await openToday(api);
    await screen.findByRole("heading", { name: "Today · since Fri Jan 2" });

    await user.click(screen.getByRole("radio", { name: "All" }));
    expect(api.Today).toHaveBeenLastCalledWith("acme/12", "", true);

    await user.click(screen.getByRole("treeitem", { name: "web 2" }));
    expect(api.Today).toHaveBeenLastCalledWith("acme/12", "acme/web", true);
    expect(screen.getByRole("tab", { name: "Today", selected: true })).toBeInTheDocument();
  });

  it("shows the notice for items hidden by an unmapped Status", async () => {
    const api = fakeApi([sidebar()], undefined, (p, r, a) => ({
      ...monday(p, r, a), notice: "3 items hidden: Status not mapped (Backlog 2, QA 1)",
    }));
    await openToday(api);

    expect(await screen.findByText("3 items hidden: Status not mapped (Backlog 2, QA 1)")).toBeInTheDocument();
  });

  it("offers the whole projects when none of today's items are mine", async () => {
    const api = fakeApi([sidebar()], undefined, (p, r, a) => empty(p, r, a, a ? 0 : 2));
    const user = await openToday(api);

    await user.click(await screen.findByRole("button", { name: "Show all" }));

    expect(api.Today).toHaveBeenLastCalledWith("acme/12", "", true);
    expect(await screen.findByText("Nothing for today")).toBeInTheDocument();
  });

  it("shows the projects that failed to load next to the rest", async () => {
    const broken: PinnedProject = { ...reading, ref: "acme/3", number: 3, title: "Platform", error: "HTTP 502" };
    await openToday(fakeApi([sidebar(false, broken)], undefined, monday));

    expect(await screen.findByText("Error: acme/3: HTTP 502")).toBeInTheDocument();
    expect(group(/In progress/)).toHaveLength(2);
  });

  it("goes back to the Issues tab", async () => {
    const api = fakeApi([sidebar()], undefined, monday);
    const user = await openToday(api);
    await user.click(screen.getByRole("tab", { name: "Issues" }));

    expect(screen.getByRole("tab", { name: "Issues", selected: true })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: /Today/ })).not.toBeInTheDocument();
  });
});
