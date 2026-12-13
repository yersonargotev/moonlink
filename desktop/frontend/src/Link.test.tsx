import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { PinnedProject } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: true, projects: [roadmap] };

async function openPicker() {
  const user = userEvent.setup();
  const api = fakeApi([sidebar]);
  api.Repositories.mockResolvedValue([
    { repo: "acme/web", linked: true },
    { repo: "acme/api", linked: false },
    { repo: "acme/docs", linked: false },
  ]);
  render(<App api={api} />);
  await screen.findByText("No issues");
  await user.click(screen.getByRole("button", { name: "Link repositories" }));
  const picker = screen.getByRole("dialog", { name: "Link repositories · Roadmap" });
  await within(picker).findByRole("option", { name: "acme/docs" });
  return { user, api, picker };
}

describe("linking project repositories", () => {
  it("lists the linked repositories first, marked, then the owner's others", async () => {
    const { api, picker } = await openPicker();

    expect(api.Repositories).toHaveBeenCalledWith("acme/12");
    expect(within(picker).getAllByRole("option").map((o) => o.getAttribute("aria-label"))).toEqual([
      "acme/web, linked", "acme/api", "acme/docs",
    ]);
  });

  it("filters as you type and links the repository picked, reporting it", async () => {
    const { user, api, picker } = await openPicker();

    await user.type(within(picker).getByRole("combobox", { name: "Filter repositories" }), "doc");
    expect(within(picker).getAllByRole("option")).toHaveLength(1);
    await user.keyboard("{Enter}");

    expect(api.Link).toHaveBeenCalledWith("acme/12", "acme/docs", true);
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Linked acme/docs to acme/12");
    expect(screen.queryByRole("dialog", { name: /Link repositories/ })).not.toBeInTheDocument();
  });

  it("asks before unlinking a linked repository", async () => {
    const { user, api, picker } = await openPicker();

    await user.click(within(picker).getByRole("option", { name: "acme/web, linked" }));
    expect(api.Link).not.toHaveBeenCalled();
    expect(within(picker).getByText("Unlink acme/web from acme/12?")).toBeInTheDocument();
    await user.click(within(picker).getByRole("button", { name: "Unlink" }));

    expect(api.Link).toHaveBeenCalledWith("acme/12", "acme/web", false);
    expect(await screen.findByRole("status", { name: "Last write" })).toHaveTextContent("Unlinked acme/web from acme/12");
  });

  it("reports a failed link", async () => {
    const { user, api } = await openPicker();
    api.Link.mockRejectedValueOnce(new Error("could not link acme/api to acme/12: forbidden"));

    await user.keyboard("{ArrowDown}{Enter}");

    expect(api.Link).toHaveBeenCalledWith("acme/12", "acme/api", true);
    expect(await screen.findByRole("alert", { name: "Last write" })).toHaveTextContent("forbidden");
  });

  it("closes on escape, and opens from the command palette too", async () => {
    const { user } = await openPicker();

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog", { name: /Link repositories/ })).not.toBeInTheDocument();

    await user.keyboard("{Meta>}k{/Meta}");
    await user.keyboard("link repositories{Enter}");
    expect(await screen.findByRole("dialog", { name: "Link repositories · Roadmap" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Filter repositories" })).toHaveFocus();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog", { name: /Link repositories/ })).not.toBeInTheDocument();

    await user.keyboard("L"); // as in the TUI
    expect(await screen.findByRole("dialog", { name: "Link repositories · Roadmap" })).toBeInTheDocument();
  });
});
