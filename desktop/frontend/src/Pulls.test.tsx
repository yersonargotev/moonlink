import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { Conversation, Message, PinnedProject, PullList, PullRow, ReviewThread, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [{ repo: "acme/api", items: 4 }, { repo: "acme/web", items: 5 }],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: false, projects: [roadmap] };

function pull(ref: string, title: string, fields: Partial<PullRow> = {}): PullRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/pull/${number}`, state: "open", review: "",
    checks: "", status: "", statusGroup: "", inProject: true, assignees: [], labels: [], updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

// ReviewRequestsBoard's mine scope as internal/desktop's PullRequests serves it.
function mine(source: Source, repo: string, all: boolean): PullList {
  return {
    source, repo, all, shown: 3, total: 10, cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } } },
    rows: [
      pull("acme/web#21", "Fix login redirect"),
      pull("acme/web#50", "Rotate session keys", { review: "requested", status: "In Progress", statusGroup: "in_progress" }),
      pull("acme/web#53", "Trim cookie size", { review: "requested", inProject: false }),
    ],
  };
}

function message(fields: Partial<Message>): Message {
  return { id: "", author: "", association: "", createdAt: "", edited: false, bodyHTML: "", url: "", hidden: false,
    hiddenLabel: "", reactions: "", review: "", reviewThreads: [], ...fields };
}

function thread(fields: Partial<ReviewThread>): ReviewThread {
  return { id: "", anchor: "", resolved: false, outdated: false, folded: false, diff: [], comments: [], ...fields };
}

// fake.PullRequestConversation as internal/desktop's Conversation serves it.
const fixRedirect: Conversation = {
  ref: "acme/web#21", title: "Fix login redirect", url: "https://github.com/acme/web/pull/21", pullRequests: [],
  description: message({ id: "PR_1", author: "alice", association: "member", bodyHTML: "<p>Sets the session cookie.</p>" }),
  entries: [
    message({ id: "PRR_1", author: "bob", review: "changes requested", bodyHTML: "<p>Please add a test.</p>", reviewThreads: [
      thread({ id: "PRRT_1", anchor: "auth/session.go:42",
        diff: ["@@ -38,6 +38,6 @@ func setSession(w http.ResponseWriter, s Session) {", "-        Path:  \"/api\",",
          "+        Path:  \"/\","],
        comments: [
          message({ id: "PRRC_1", author: "bob", bodyHTML: "<p>This drops the cookie's Secure flag.</p>" }),
          message({ id: "PRRC_6", author: "eve", hidden: true, hiddenLabel: "hidden: spam", bodyHTML: "<p>Cheap cookies</p>" }),
          message({ id: "PRRC_4", author: "alice", bodyHTML: "<p>Restored it in the last commit.</p>" }),
        ] }),
      thread({ id: "PRRT_2", anchor: "auth/session_test.go:10-14", resolved: true, folded: true, diff: ["@@ -0,0 +1,14 @@"],
        comments: [
          message({ id: "PRRC_2", author: "bob", bodyHTML: "<p>Cover the redirect here too.</p>" }),
          message({ id: "PRRC_3", author: "alice", bodyHTML: "<p>Done.</p>" }),
        ] }),
    ] }),
    message({ id: "IC_21", author: "carol", bodyHTML: "<p>Tried it locally.</p>" }),
    message({ id: "PRR_2", author: "bob", review: "approved" }),
  ],
};

async function openPRs(api: ReturnType<typeof fakeApi>) {
  const user = userEvent.setup();
  render(<App api={api} />);
  await user.click(await screen.findByRole("tab", { name: "PRs" }));
  return user;
}

describe("PRs tab", () => {
  it("sits between Issues and Today and lists the project's pull requests with the user's review requests", async () => {
    const api = fakeApi([sidebar], undefined, undefined, undefined, mine);
    await openPRs(api);

    expect(screen.getAllByRole("tab").map((t) => t.textContent)).toEqual(["Issues", "PRs", "Today"]);
    expect(screen.getByRole("tab", { name: "PRs", selected: true })).toBeInTheDocument();
    const list = await screen.findByRole("listbox", { name: "Pull requests" });
    const rows = within(list).getAllByRole("option");
    expect(rows.map((r) => r.getAttribute("aria-label"))).toEqual([
      "#21 Fix login redirect", "#50 Rotate session keys", "#53 Trim cookie size",
    ]);
    expect(rows[1]).toHaveTextContent("requested");
    expect(rows[1]).toHaveTextContent("In Progress");
    expect(rows[1]).toHaveTextContent("open");
    expect(screen.getByText("mine 3/10")).toBeInTheDocument();
    expect(api.PullRequests).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "", false);
    expect(api.SaveUIState).toHaveBeenLastCalledWith({ source: { kind: "", ref: "" }, tab: "prs", panes: {} });
  });

  it("shows each Label in the Labels column as a dot in its color, related pull requests included", async () => {
    const labelled = (source: Source, repo: string, all: boolean) => {
      const list = mine(source, repo, all);
      list.rows![2] = { ...list.rows![2], labels: [{ name: "security", color: "ee0701" }] };
      return list;
    };
    await openPRs(fakeApi([sidebar], undefined, undefined, undefined, labelled));

    const row = await screen.findByRole("option", { name: "#53 Trim cookie size, labels: security" });
    expect(within(row).getByText("security").closest(".lab")!.querySelector(".dot")).toHaveStyle({ background: "#ee0701" });
  });

  it("shows each pull request's checks cell in its color, empty when it has none", async () => {
    const checked = (source: Source, repo: string, all: boolean) => {
      const list = mine(source, repo, all);
      list.rows![0] = { ...list.rows![0], checks: "failing" };
      list.rows![1] = { ...list.rows![1], checks: "conflict" };
      return list;
    };
    await openPRs(fakeApi([sidebar], undefined, undefined, undefined, checked));

    const rows = within(await screen.findByRole("listbox", { name: "Pull requests" })).getAllByRole("option");
    expect(within(rows[0]).getByText("failing")).toHaveClass("checks", "checks-failing");
    expect(within(rows[1]).getByText("conflict")).toHaveClass("checks", "checks-conflict");
    expect(rows[2].querySelector(".checks")).toHaveTextContent(/^$/);
    expect(rows[2].querySelector(".checks")).not.toHaveClass("checks-failing");
  });

  it("follows the scope and the narrowing", async () => {
    const api = fakeApi([sidebar], undefined, undefined, undefined, mine);
    const user = await openPRs(api);
    await screen.findByRole("listbox", { name: "Pull requests" });

    await user.click(screen.getByRole("radio", { name: "All" }));
    expect(api.PullRequests).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "", true);
    await user.click(screen.getByRole("treeitem", { name: "web 5" }));
    expect(api.PullRequests).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "acme/web", true);
    expect(screen.getByRole("tab", { name: "PRs", selected: true })).toBeInTheDocument();
  });

  it("opens on the PRs tab when it was the last one", async () => {
    const api = fakeApi([sidebar], undefined, undefined, undefined, mine);
    api.UIState.mockResolvedValue({ source: { kind: "project", ref: "acme/12" }, tab: "prs", panes: {} });
    render(<App api={api} />);

    expect(await screen.findByRole("tab", { name: "PRs", selected: true })).toBeInTheDocument();
    expect(await screen.findByRole("listbox", { name: "Pull requests" })).toBeInTheDocument();
  });

  it("offers the whole project when none of its pull requests are mine", async () => {
    const api = fakeApi([sidebar], undefined, undefined, undefined, (source, repo, all) => ({
      source, repo, all, shown: 0, total: all ? 0 : 4, rows: [], cut: "", statusFields: {},
    }));
    const user = await openPRs(api);

    expect(await screen.findByText("None of the 4 pull requests are yours.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show all" }));
    expect(await screen.findByText("No pull requests")).toBeInTheDocument();
  });

  it("shows a pull request's conversation with its reviews in order and their review threads folded", async () => {
    const api = fakeApi([sidebar], undefined, undefined, async () => fixRedirect, mine);
    const user = await openPRs(api);
    const pane = screen.getByRole("complementary", { name: "Detail" });
    expect(pane).toHaveTextContent("Select a pull request to read its conversation.");

    await user.click(await screen.findByRole("option", { name: "#21 Fix login redirect" }));

    expect(api.Conversation).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#21");
    expect(screen.getByRole("option", { name: "#21 Fix login redirect" })).toHaveAttribute("aria-selected", "true");
    const feed = await within(pane).findByRole("feed", { name: "Conversation" });
    const entries = within(feed).getAllByRole("article").filter((a) => a.parentElement === feed);
    expect(entries.map((e) => e.getAttribute("aria-label"))).toEqual(["alice", "bob", "carol", "bob"]);
    expect(entries[1]).toHaveTextContent("changes requested");
    expect(entries[3]).toHaveTextContent("approved");

    const open = within(entries[1]).getByRole("button", { name: /auth\/session\.go:42/ });
    expect(open).toHaveAttribute("aria-expanded", "true");
    const diff = within(entries[1]).getByRole("region", { name: "Diff of auth/session.go:42" });
    expect(diff).toHaveTextContent('+        Path:  "/",', { normalizeWhitespace: false });
    expect(within(entries[1]).getByText("This drops the cookie's Secure flag.")).toBeInTheDocument();
    expect(within(entries[1]).getByRole("button", { name: "▸ hidden: spam · eve" })).toBeInTheDocument();

    const resolved = within(entries[1]).getByRole("button", { name: /auth\/session_test\.go:10-14/ });
    expect(resolved).toHaveAttribute("aria-expanded", "false");
    expect(resolved).toHaveTextContent("resolved · 2 comments");
    expect(within(entries[1]).queryByText("Cover the redirect here too.")).not.toBeInTheDocument();
    await user.click(resolved);
    expect(within(entries[1]).getByText("Cover the redirect here too.")).toBeInTheDocument();
    await user.click(open);
    expect(within(entries[1]).queryByText("This drops the cookie's Secure flag.")).not.toBeInTheDocument();
  });

  it("keeps each tab's selected item apart", async () => {
    const api = fakeApi([sidebar], undefined, undefined, async () => fixRedirect, mine);
    const user = await openPRs(api);
    await user.click(await screen.findByRole("option", { name: "#21 Fix login redirect" }));
    const pane = screen.getByRole("complementary", { name: "Detail" });
    await within(pane).findByRole("heading", { name: "Fix login redirect" });

    await user.click(screen.getByRole("tab", { name: "Issues" }));

    expect(pane).toHaveTextContent("Select an issue to read its conversation.");
  });
});
