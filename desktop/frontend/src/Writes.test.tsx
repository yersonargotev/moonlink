import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { IssueList, IssueRow, PinnedProject, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [{ repo: "acme/api", items: 1 }, { repo: "acme/web", items: 1 }],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: false, projects: [roadmap] };

function row(ref: string, fields: Partial<IssueRow> = {}): IssueRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title: "", url: `https://github.com/${repo}/issues/${number}`, state: "open",
    status: "", statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1, children: false,
    updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

/** The Roadmap as the service holds it: what GitHub has, with the local edits replayed over it. */
function roadmapBoard() {
  const rows = [
    row("acme/web#18", { title: "Fix login", status: "Todo", statusGroup: "up_next", assignees: ["carol"] }),
    row("acme/api#5", { title: "Rate limit search", status: "Done", statusGroup: "done" }),
  ];
  const issues = (source: Source, repo: string, all: boolean): IssueList => {
    const shown = rows.filter((r) => (!repo || r.repo === repo) && (all || (r.assignees ?? []).includes("alice")));
    return { source, repo, all, shown: shown.length, total: rows.length, rows: shown.map((r) => ({ ...r })),
      cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } } }, repositories: ["acme/api", "acme/web"] };
  };
  return { rows, issues };
}

async function openFixLogin() {
  const user = userEvent.setup();
  const board = roadmapBoard();
  const api = fakeApi([{ ...sidebar, all: true }], board.issues);
  render(<App api={api} />);
  await user.click(await screen.findByRole("treeitem", { name: "#18 Fix login" }));
  const pane = screen.getByRole("complementary", { name: "Detail" });
  return { user, api, board, pane };
}

/** A promise the test settles by hand, to look at the window while GitHub has not answered. */
function deferred<T>() {
  let resolve!: (v: T) => void, reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe("the item actions", () => {
  it("show once, for the item open, after another item opens", async () => {
    const { user } = await openFixLogin();

    await user.click(screen.getByRole("treeitem", { name: "#5 Rate limit search" }));

    const pane = screen.getByRole("complementary", { name: "Detail" });
    expect(within(pane).getAllByRole("toolbar", { name: "Item actions" })).toHaveLength(1);
    expect(within(pane).getByRole("combobox", { name: "Status" })).toHaveValue("Done");
  });
});

describe("setting an item's Status", () => {
  it("shows the new Status at once, sets it as the owning profile, and reports it", async () => {
    const { user, api, board, pane } = await openFixLogin();
    const answer = deferred<string>();
    api.SetStatus.mockReturnValueOnce(answer.promise);

    const status = within(pane).getByRole("combobox", { name: "Status" });
    expect(status).toHaveValue("Todo");
    await user.selectOptions(status, "In Progress");

    expect(api.SetStatus).toHaveBeenCalledWith("acme/12", "acme/web#18", "In Progress");
    expect(screen.getByRole("treeitem", { name: "#18 Fix login" })).toHaveTextContent("In Progress");
    board.rows[0] = { ...board.rows[0], status: "In Progress", statusGroup: "in_progress" }; // GitHub has it now
    answer.resolve("Set acme/web#18 to In Progress");

    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Set acme/web#18 to In Progress");
    await waitFor(() => expect(screen.getByRole("treeitem", { name: "#18 Fix login" }).querySelector(".status-in-progress")).not.toBeNull());
  });

  it("colours the new Status at once, before GitHub answers", async () => {
    const { user, api, pane } = await openFixLogin();
    api.SetStatus.mockReturnValueOnce(new Promise(() => {})); // GitHub has not answered

    await user.selectOptions(within(pane).getByRole("combobox", { name: "Status" }), "In Progress");

    expect(screen.getByRole("treeitem", { name: "#18 Fix login" }).querySelector(".status-in-progress")).toHaveTextContent("In Progress");
  });

  it("reports a failed write and rolls the Status back", async () => {
    const { user, api, pane } = await openFixLogin();
    api.SetStatus.mockRejectedValueOnce(new Error("could not set acme/web#18 to Done: forbidden"));

    await user.selectOptions(within(pane).getByRole("combobox", { name: "Status" }), "Done");

    expect(await screen.findByRole("alert")).toHaveTextContent("could not set acme/web#18 to Done: forbidden");
    expect(screen.getByRole("treeitem", { name: "#18 Fix login" })).toHaveTextContent("Todo");
    expect(within(pane).getByRole("combobox", { name: "Status" })).toHaveValue("Todo");
  });
});

describe("assigning", () => {
  it("assigns the owning profile's user and shows it", async () => {
    const { user, api, board, pane } = await openFixLogin();
    api.Assign.mockImplementationOnce(async () => {
      board.rows[0] = { ...board.rows[0], assignees: ["carol", "alice"] };
      return "Assigned alice to acme/web#18";
    });

    await user.click(within(pane).getByRole("button", { name: "Assign me" }));

    expect(api.Assign).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#18");
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Assigned alice to acme/web#18");
    await waitFor(() => expect(screen.getByRole("treeitem", { name: "#18 Fix login" })).toHaveTextContent("carol, alice"));
  });

  it("reports a failed assignment", async () => {
    const { user, api, pane } = await openFixLogin();
    api.Assign.mockRejectedValueOnce(new Error("could not assign acme/web#18: forbidden"));

    await user.click(within(pane).getByRole("button", { name: "Assign me" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("could not assign acme/web#18: forbidden");
    expect(screen.getByRole("treeitem", { name: "#18 Fix login" })).not.toHaveTextContent("alice");
  });
});

describe("commenting", () => {
  it("posts the comment, clears the composer, and reads the conversation again", async () => {
    const { user, api, pane } = await openFixLogin();
    const reads = api.Conversation.mock.calls.length;

    await user.type(within(pane).getByRole("textbox", { name: "Comment" }), "On it");
    await user.click(within(pane).getByRole("button", { name: "Comment" }));

    expect(api.Comment).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#18", "On it");
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Commented on acme/web#18");
    expect(within(pane).getByRole("textbox", { name: "Comment" })).toHaveValue("");
    await waitFor(() => expect(api.Conversation.mock.calls.length).toBeGreaterThan(reads));
  });

  it("keeps the text of a failed comment so it can be sent again", async () => {
    const { user, api, pane } = await openFixLogin();
    api.Comment.mockRejectedValueOnce(new Error("could not comment on acme/web#18: locked"));

    await user.type(within(pane).getByRole("textbox", { name: "Comment" }), "On it");
    await user.click(within(pane).getByRole("button", { name: "Comment" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("locked");
    expect(within(pane).getByRole("textbox", { name: "Comment" })).toHaveValue("On it");
  });
});

describe("creating an issue", () => {
  async function openForm(all = true) {
    const user = userEvent.setup();
    const board = roadmapBoard();
    const api = fakeApi([{ ...sidebar, all }], board.issues);
    render(<App api={api} />);
    await screen.findByRole("tree", { name: all ? "Issues" : "My work, projects, and repositories" });
    await user.click(await screen.findByRole("button", { name: "New issue" }));
    const form = within(screen.getByRole("complementary", { name: "Detail" })).getByRole("form", { name: /New issue/ });
    return { user, api, board, form };
  }

  it("creates it in the chosen repository with its Status, lists it, and opens it", async () => {
    const { user, api, board, form } = await openForm();
    api.CreateIssue.mockImplementationOnce(async (_, n) => {
      board.rows.push(row("acme/api#100", { title: n.title, status: n.status, assignees: ["alice"] }));
      return { ref: "acme/api#100", url: "https://github.com/acme/api/issues/100", mine: true,
        message: "Created acme/api#100 https://github.com/acme/api/issues/100", problem: "" };
    });

    await user.selectOptions(within(form).getByRole("combobox", { name: "Repository" }), "acme/api");
    await user.type(within(form).getByRole("textbox", { name: "Title" }), "Export CSV");
    await user.type(within(form).getByRole("textbox", { name: "Body" }), "As a file");
    await user.selectOptions(within(form).getByRole("combobox", { name: "Status" }), "Todo");
    await user.click(within(form).getByRole("button", { name: "Create" }));

    expect(api.CreateIssue).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, { repo: "acme/api", title: "Export CSV", body: "As a file", status: "Todo" });
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Created acme/api#100");
    expect(await screen.findByRole("treeitem", { name: "#100 Export CSV" })).toHaveAttribute("aria-selected", "true");
    expect(screen.queryByRole("form", { name: /New issue/ })).not.toBeInTheDocument();
  });

  it("switches to the whole project when the new issue is not the user's", async () => {
    const { user, api, board, form } = await openForm(false);
    api.CreateIssue.mockImplementationOnce(async (_, n) => {
      board.rows.push(row("acme/web#100", { title: n.title }));
      return { ref: "acme/web#100", url: "", mine: false, message: "Created acme/web#100", problem: "" };
    });

    await user.type(within(form).getByRole("textbox", { name: "Title" }), "Export CSV");
    await user.click(within(form).getByRole("button", { name: "Create" }));

    expect(await screen.findByRole("treeitem", { name: "#100 Export CSV" })).toBeInTheDocument();
    expect(api.Issues).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "", true);
  });

  it("keeps the form and what was typed when nothing was created", async () => {
    const { user, api, form } = await openForm();
    api.CreateIssue.mockRejectedValueOnce(new Error("title is empty"));

    await user.type(within(form).getByRole("textbox", { name: "Body" }), "No title");
    await user.click(within(form).getByRole("button", { name: "Create" }));

    expect(await within(form).findByRole("alert")).toHaveTextContent("title is empty");
    expect(within(form).getByRole("textbox", { name: "Body" })).toHaveValue("No title");
  });

  it("reports an issue created but not fully set up", async () => {
    const { user, api, form } = await openForm();
    api.CreateIssue.mockResolvedValueOnce({ ref: "acme/web#100", url: "https://github.com/acme/web/issues/100", mine: true,
      message: "created acme/web#100 (https://github.com/acme/web/issues/100) but could not add it to acme/12: forbidden",
      problem: "created acme/web#100 (https://github.com/acme/web/issues/100) but could not add it to acme/12: forbidden" });

    await user.type(within(form).getByRole("textbox", { name: "Title" }), "Export CSV");
    await user.click(within(form).getByRole("button", { name: "Create" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("could not add it to acme/12: forbidden");
  });

  it("closes on Cancel without creating anything", async () => {
    const { user, api, form } = await openForm();

    await user.click(within(form).getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("form", { name: /New issue/ })).not.toBeInTheDocument();
    expect(api.CreateIssue).not.toHaveBeenCalled();
  });
});

describe("writing a sub-issue", () => {
  it("offers the same writes as any issue", async () => {
    const user = userEvent.setup();
    const rows = [
      row("acme/web#18", { title: "Login revamp", children: true, subIssues: { completed: 0, total: 1 } }),
      row("acme/web#19", { title: "Login form", parent: "acme/web#18", depth: 1, up: 0, status: "Todo" }),
    ];
    const issues = (source: Source, repo: string, all: boolean): IssueList => ({
      source, repo, all, shown: rows.length, total: rows.length, rows, cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } } }, repositories: [],
    });
    const api = fakeApi([{ ...sidebar, all: true }], issues);
    render(<App api={api} />);
    await user.click(await screen.findByRole("treeitem", { name: "#19 Login form" }));
    const pane = screen.getByRole("complementary", { name: "Detail" });

    await user.selectOptions(within(pane).getByRole("combobox", { name: "Status" }), "Done");
    await user.click(within(pane).getByRole("button", { name: "Assign me" }));
    await user.type(within(pane).getByRole("textbox", { name: "Comment" }), "Done");
    await user.click(within(pane).getByRole("button", { name: "Comment" }));

    expect(api.SetStatus).toHaveBeenCalledWith("acme/12", "acme/web#19", "Done");
    expect(api.Assign).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#19");
    expect(api.Comment).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#19", "Done");
  });
});
