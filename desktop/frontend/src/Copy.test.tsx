import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { IssueList, IssueRow, PinnedProject, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: true, projects: [roadmap] };
const fixLogin: IssueRow = {
  ref: "acme/web#18", repo: "acme/web", number: 18, title: "Fix login", url: "https://github.com/acme/web/issues/18",
  state: "open", project: "acme/12", profile: "", status: "", statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1, children: false,
  updatedAt: "",
};
const issues = (source: Source, repo: string, all: boolean): IssueList => ({
  source, repo, all, shown: 1, total: 1, rows: [fixLogin], cut: "", statusFields: {}, repositories: [],
});

async function openFixLogin() {
  const user = userEvent.setup();
  const api = fakeApi([sidebar], issues);
  api.CopyTargets.mockResolvedValue([
    { label: "URL", value: "https://github.com/acme/web/issues/18" },
    { label: "Reference", value: "acme/web#18" },
    { label: "PR acme/web#21", value: "https://github.com/acme/web/pull/21" },
  ]);
  render(<App api={api} />);
  await user.click(await screen.findByRole("treeitem", { name: "#18 Fix login" }));
  return { user, api, pane: screen.getByRole("complementary", { name: "Detail" }) };
}

describe("copying", () => {
  it("offers what the TUI's copy menu does and copies the one picked, reporting it", async () => {
    const { user, api, pane } = await openFixLogin();

    await user.click(within(pane).getByRole("button", { name: "Copy" }));
    const menu = await within(pane).findByRole("menu", { name: "Copy" });
    expect(api.CopyTargets).toHaveBeenCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#18");
    expect(within(menu).getAllByRole("menuitem").map((m) => m.textContent)).toEqual([
      "URL https://github.com/acme/web/issues/18", "Reference acme/web#18", "PR acme/web#21 https://github.com/acme/web/pull/21",
    ]);
    await user.click(within(menu).getByRole("menuitem", { name: /^Reference/ }));

    expect(api.Copy).toHaveBeenCalledWith("acme/web#18");
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Copied acme/web#18");
    expect(within(pane).queryByRole("menu")).not.toBeInTheDocument();
  });

  it("opens with y on the list, as in the TUI, and closes on escape", async () => {
    const { user, pane } = await openFixLogin();
    screen.getByRole("treeitem", { name: "#18 Fix login" }).focus();

    await user.keyboard("y");
    const menu = await within(pane).findByRole("menu", { name: "Copy" });
    expect(await within(menu).findByRole("menuitem", { name: /^URL/ })).toHaveFocus();
    await user.keyboard("{Escape}");

    expect(within(pane).queryByRole("menu")).not.toBeInTheDocument();
  });

  it("opens from the command palette", async () => {
    const { user, pane } = await openFixLogin();

    await user.keyboard("{Meta>}k{/Meta}");
    await user.keyboard("copy acme/web#18{Enter}");

    expect(await within(pane).findByRole("menu", { name: "Copy" })).toBeInTheDocument();
  });
});
