import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { IssueList, IssueRow, ItemDetail, PinnedProject, PullList, PullRow, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [{ repo: "acme/api", items: 1 }, { repo: "acme/web", items: 2 }],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: true, projects: [roadmap] };

function issue(ref: string, title: string, fields: Partial<IssueRow> = {}): IssueRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/issues/${number}`, state: "open", status: "",
    statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1, children: false, updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

function pull(ref: string, title: string, fields: Partial<PullRow> = {}): PullRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/pull/${number}`, state: "open", review: "",
    checks: "", status: "", statusGroup: "", inProject: true, assignees: [], labels: [], updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

function detail(ref: string, fields: Partial<ItemDetail> = {}): ItemDetail {
  return {
    ref, kind: "issue", title: "", url: "", state: "open", review: "", checks: null, status: "", statusGroup: "", inProject: true, comments: 0,
    project: "acme/12", projectTitle: "Roadmap", profile: "", repo: ref.split("#")[0], parent: "", parentTitle: "", subIssues: null,
    assignees: [], labels: [], branches: [], pullRequests: [], author: "", ...fields,
  };
}

const issues = (source: Source, repo: string, all: boolean): IssueList => ({
  source, repo, all, shown: 3, total: 3, cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } } }, repositories: [],
  rows: [
    issue("acme/web#18", "Login revamp", { children: true, status: "In Progress", statusGroup: "in_progress",
      subIssues: { completed: 1, total: 3 } }),
    issue("acme/api#5", "Rate limit login", { depth: 1, up: 0, parent: "acme/web#18", status: "Todo", statusGroup: "up_next" }),
    issue("acme/web#30", "Dark mode"),
  ],
});

const pulls = (source: Source, repo: string, all: boolean): PullList => ({
  source, repo, all, shown: 2, total: 1, cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: {} } },
  rows: [
    pull("acme/web#50", "Rotate session keys", { review: "requested", status: "In Progress", statusGroup: "in_progress" }),
    pull("acme/web#53", "Trim cookie size", { inProject: false }),
    pull("acme/web#54", "Drop legacy tokens", { state: "merged" }),
  ],
});

// What internal/desktop's Detail serves for each item.
const details: Record<string, ItemDetail> = {
  "acme/web#18": detail("acme/web#18", { title: "Login revamp", url: "https://github.com/acme/web/issues/18",
    status: "In Progress", statusGroup: "in_progress", comments: 2, subIssues: { completed: 1, total: 3 },
    assignees: ["alice", "carol"], labels: [{ name: "bug", color: "d73a4a" }, { name: "good first issue", color: "7057ff" }],
    branches: ["18-login"], pullRequests: ["acme/web#21", "acme/web#22"] }),
  "acme/api#5": detail("acme/api#5", { title: "Rate limit login", status: "Todo", statusGroup: "up_next", comments: 1,
    parent: "acme/web#18", parentTitle: "Login revamp" }),
  "acme/web#30": detail("acme/web#30", { title: "Dark mode" }),
  "acme/web#50": detail("acme/web#50", { kind: "pull_request", title: "Rotate session keys", state: "draft", review: "requested",
    status: "In Progress", statusGroup: "in_progress", author: "bob", branches: ["50-keys"] }),
  "acme/web#53": detail("acme/web#53", { kind: "pull_request", title: "Trim cookie size", inProject: false, author: "bob",
    checks: { checks: "pending", conflict: true } }),
  "acme/web#54": detail("acme/web#54", { kind: "pull_request", title: "Drop legacy tokens", state: "merged", author: "bob" }),
};

const app = (served: Record<string, ItemDetail> = details) =>
  fakeApi([sidebar], issues, undefined, undefined, pulls, async (_, ref) => ({ ...served[ref] }));

/** Opens the item named name in tab, and returns the detail header. */
async function open(api: ReturnType<typeof fakeApi>, name: string, tab = "Issues") {
  const user = userEvent.setup();
  render(<App api={api} />);
  await user.click(await screen.findByRole("tab", { name: tab }));
  await user.click(await screen.findByRole(tab === "PRs" ? "option" : "treeitem", { name }));
  const pane = screen.getByRole("complementary", { name: "Detail" });
  await within(pane).findByRole("heading", { level: 2 });
  return { user, pane, header: within(pane).getByRole("group", { name: "Item details" }) };
}

/** The value of the header's field name, or undefined when the header leaves it out. */
const field = (header: HTMLElement, name: string) => within(header).queryByRole("group", { name });

describe("the detail header", () => {
  it("shows an issue's facts as the TUI detail does, above the item actions and the conversation", async () => {
    const { pane, header } = await open(app(), "#18 Login revamp");

    expect(within(pane).getByRole("heading", { level: 2, name: "Login revamp" })).toBeInTheDocument();
    expect(within(header).getByRole("link", { name: "acme/web#18" })).toHaveAttribute("href", "https://github.com/acme/web/issues/18");
    expect(field(header, "State")).toHaveTextContent("open");
    expect(field(header, "Review")).toBeNull();
    expect(field(header, "Status")).toHaveTextContent("In Progress");
    expect(field(header, "Comments")).toHaveTextContent("2 comments");
    expect(field(header, "Project")).toHaveTextContent("acme/12 Roadmap");
    expect(field(header, "Repo")).toHaveTextContent("acme/web");
    expect(field(header, "Parent")).toBeNull();
    expect(field(header, "Sub-issues")).toHaveTextContent("1/3");
    expect(field(header, "Assignees")).toHaveTextContent("alice, carol");
    expect(within(field(header, "Labels")!).getAllByText(/bug|good first issue/).map((l) => l.textContent)).toEqual(["bug", "good first issue"]);
    expect(field(header, "Branch")).toHaveTextContent("18-login");
    expect(field(header, "PRs")).toHaveTextContent("acme/web#21, acme/web#22");
    expect(field(header, "Author")).toBeNull();

    const actions = within(pane).getByRole("toolbar", { name: "Item actions" });
    expect(header.compareDocumentPosition(actions) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("colours state, review, and Status as their list cells", async () => {
    const { header } = await open(app(), "#50 Rotate session keys", "PRs");

    expect(field(header, "State")).toHaveClass("pr-state", "draft");
    expect(field(header, "Review")).toHaveTextContent("requested");
    expect(field(header, "Review")).toHaveClass("review", "review-requested");
    expect(field(header, "Status")).toHaveClass("status", "status-in-progress");
  });

  it("shows a pull request's author in place of linked pull requests", async () => {
    const { header } = await open(app(), "#50 Rotate session keys", "PRs");

    expect(field(header, "Author")).toHaveTextContent("bob");
    expect(field(header, "PRs")).toBeNull();
    expect(field(header, "Branch")).toHaveTextContent("50-keys");
  });

  it("shows an open pull request's Checks and Conflict as two fields in their colors", async () => {
    const { header } = await open(app(), "#53 Trim cookie size", "PRs");

    expect(field(header, "Checks")).toHaveTextContent("pending");
    expect(field(header, "Checks")).toHaveClass("checks", "checks-pending");
    expect(field(header, "Conflict")).toHaveTextContent("yes");
    expect(field(header, "Conflict")).toHaveClass("checks-conflict");
  });

  it("shows an em dash for no Checks and no for no Conflict", async () => {
    const served = { ...details, "acme/web#50": { ...details["acme/web#50"], checks: { checks: "", conflict: false } } };
    const { header } = await open(app(served), "#50 Rotate session keys", "PRs");

    expect(field(header, "Checks")).toHaveTextContent("—");
    expect(field(header, "Conflict")).toHaveTextContent("no");
  });

  it("shows no Checks or Conflict for an issue", async () => {
    const issue = await open(app(), "#18 Login revamp");
    expect(field(issue.header, "Checks")).toBeNull();
    expect(field(issue.header, "Conflict")).toBeNull();
  });

  it("shows no Checks or Conflict for a merged pull request", async () => {
    const { header } = await open(app(), "#54 Drop legacy tokens", "PRs");
    expect(field(header, "Checks")).toBeNull();
    expect(field(header, "Conflict")).toBeNull();
  });

  it("names a sub-issue's parent with its title", async () => {
    const { header } = await open(app(), "#5 Rate limit login");

    expect(field(header, "Parent")).toHaveTextContent("acme/web#18 Login revamp");
    expect(field(header, "Sub-issues")).toBeNull();
    expect(field(header, "Comments")).toHaveTextContent("1 comment");
  });

  it("shows not in project in place of the Status of an item outside the project", async () => {
    const { header } = await open(app(), "#53 Trim cookie size", "PRs");

    expect(field(header, "Status")).toHaveTextContent("not in project");
    expect(field(header, "Status")).toHaveClass("muted");
  });

  it("shows No status and an em dash for the empty fields", async () => {
    const { header } = await open(app(), "#30 Dark mode");

    expect(field(header, "Status")).toHaveTextContent("No status");
    expect(field(header, "Status")).toHaveClass("muted");
    for (const name of ["Assignees", "Labels", "Branch", "PRs"]) expect(field(header, name)).toHaveTextContent("—");
  });

  it("updates after a Status change, an assignment, and a refresh without reopening the item", async () => {
    const served = { ...details };
    const api = app(served);
    api.SetStatus.mockImplementationOnce(async (_, ref, status) => {
      served[ref] = { ...served[ref], status, statusGroup: "done" };
      return `Set ${ref} to ${status}`;
    });
    api.Assign.mockImplementationOnce(async (_, ref) => {
      served[ref] = { ...served[ref], assignees: ["alice", "carol", "dave"] };
      return `Assigned dave to ${ref}`;
    });
    const { user, pane, header } = await open(api, "#5 Rate limit login");

    await user.selectOptions(within(pane).getByRole("combobox", { name: "Status" }), "Done");
    await waitFor(() => expect(field(header, "Status")).toHaveTextContent("Done"));
    expect(field(header, "Status")).toHaveClass("status-done");

    await user.click(within(pane).getByRole("button", { name: "Assign me" }));
    await waitFor(() => expect(field(header, "Assignees")).toHaveTextContent("alice, carol, dave"));

    served["acme/api#5"] = { ...served["acme/api#5"], comments: 4 };
    await act(async () => api.menuRefresh());
    await waitFor(() => expect(field(header, "Comments")).toHaveTextContent("4 comments"));
  });
});
