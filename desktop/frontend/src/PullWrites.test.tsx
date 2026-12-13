import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { PinnedProject, PullList, PullRow, Source } from "./api";

// The PRs tab offers the TUI's writes on a pull request: its Status (not on
// a related pull request, which has none), Assign me, and a comment.

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [{ repo: "acme/api", items: 1 }, { repo: "acme/web", items: 2 }],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: true, projects: [roadmap] };

function pull(ref: string, title: string, fields: Partial<PullRow> = {}): PullRow {
  const [repo, number] = ref.split("#");
  return {
    ref, repo, number: Number(number), title, url: `https://github.com/${repo}/pull/${number}`, state: "open", review: "",
    checks: "", status: "", statusGroup: "", inProject: true, assignees: [], labels: [], updatedAt: "", project: "acme/12", profile: "", ...fields,
  };
}

/** The Roadmap's pull requests as the service holds them: what GitHub has, with the local edits replayed over it. */
function roadmapPulls() {
  const rows = [
    pull("acme/web#50", "Rotate session keys", { review: "requested", status: "In Progress", statusGroup: "in_progress" }),
    pull("acme/web#53", "Trim cookie size", { review: "requested", inProject: false }),
  ];
  const pulls = (source: Source, repo: string, all: boolean): PullList => ({
    source, repo, all, shown: rows.length, total: rows.length, rows: rows.map((r) => ({ ...r })),
    cut: "", statusFields: { "acme/12": { options: ["Todo", "In Progress", "Done"], groups: { Todo: "up_next", "In Progress": "in_progress", Done: "done" } } },
  });
  return { rows, pulls };
}

async function openPull(name: string) {
  const user = userEvent.setup();
  const board = roadmapPulls();
  const api = fakeApi([sidebar], undefined, undefined, undefined, board.pulls);
  render(<App api={api} />);
  await user.click(await screen.findByRole("tab", { name: "PRs" }));
  await user.click(await screen.findByRole("option", { name }));
  const pane = screen.getByRole("complementary", { name: "Detail" });
  return { user, api, board, pane };
}

describe("writing a pull request", () => {
  it("sets its Status at once as the owning profile and reports it", async () => {
    const { user, api, board, pane } = await openPull("#50 Rotate session keys");

    const status = within(pane).getByRole("combobox", { name: "Status" });
    expect(status).toHaveValue("In Progress");
    api.SetStatus.mockImplementationOnce(async () => {
      board.rows[0] = { ...board.rows[0], status: "Done", statusGroup: "done" };
      return "Set acme/web#50 to Done";
    });
    await user.selectOptions(status, "Done");

    expect(api.SetStatus).toHaveBeenCalledWith("acme/12", "acme/web#50", "Done");
    expect(screen.getByRole("option", { name: "#50 Rotate session keys" })).toHaveTextContent("Done");
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Set acme/web#50 to Done");
    await waitFor(() =>
      expect(screen.getByRole("option", { name: "#50 Rotate session keys" }).querySelector(".status-done")).not.toBeNull(),
    );
  });

  it("reports a failed Status write and rolls it back", async () => {
    const { user, api, pane } = await openPull("#50 Rotate session keys");
    api.SetStatus.mockRejectedValueOnce(new Error("could not set acme/web#50 to Done: forbidden"));

    await user.selectOptions(within(pane).getByRole("combobox", { name: "Status" }), "Done");

    expect(await screen.findByRole("alert")).toHaveTextContent("could not set acme/web#50 to Done: forbidden");
    await waitFor(() => expect(screen.getByRole("option", { name: "#50 Rotate session keys" })).toHaveTextContent("In Progress"));
    expect(within(pane).getByRole("combobox", { name: "Status" })).toHaveValue("In Progress");
  });

  it("assigns the owning profile's user", async () => {
    const { user, api, pane } = await openPull("#50 Rotate session keys");

    await user.click(within(pane).getByRole("button", { name: "Assign me" }));

    expect(api.Assign).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#50");
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Assigned alice to acme/web#50");
  });

  it("posts a comment and reads the conversation again", async () => {
    const { user, api, pane } = await openPull("#50 Rotate session keys");
    const reads = api.Conversation.mock.calls.length;

    await user.type(within(pane).getByRole("textbox", { name: "Comment" }), "Looks good");
    await user.click(within(pane).getByRole("button", { name: "Comment" }));

    expect(api.Comment).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#50", "Looks good");
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Commented on acme/web#50");
    expect(within(pane).getByRole("textbox", { name: "Comment" })).toHaveValue("");
    await waitFor(() => expect(api.Conversation.mock.calls.length).toBeGreaterThan(reads));
  });

  it("offers no Status on a related pull request, only Assign me and a comment", async () => {
    const { user, api, pane } = await openPull("#53 Trim cookie size");

    expect(within(pane).queryByRole("combobox", { name: "Status" })).not.toBeInTheDocument();
    await user.click(within(pane).getByRole("button", { name: "Assign me" }));
    await user.type(within(pane).getByRole("textbox", { name: "Comment" }), "Ship it");
    await user.click(within(pane).getByRole("button", { name: "Comment" }));

    expect(api.Assign).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#53");
    expect(api.Comment).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#53", "Ship it");
  });
});
