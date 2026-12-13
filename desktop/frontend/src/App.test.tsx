import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi as fake, type ScriptedSidebar } from "./fakeApi";
import type { PinnedProject, UIState } from "./api";

const fakeApi = (...sidebars: ScriptedSidebar[]) => fake(sidebars);

function remembering(ui: UIState, ...sidebars: ScriptedSidebar[]) {
  const api = fakeApi(...sidebars);
  api.UIState.mockResolvedValue(ui);
  return api;
}

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap",
  url: "https://github.com/orgs/acme/projects/12", profile: "work", repos: [],
};
const sideProject: PinnedProject = {
  ref: "alice-labs/3", owner: "alice-labs", number: 3, title: "Side project",
  url: "https://github.com/orgs/alice-labs/projects/3", profile: "personal", repos: [],
};

describe("sidebar", () => {
  it("lists the pinned projects under their owners, with the profile that reads each", async () => {
    render(<App api={fakeApi({ onboarding: null, all: false, projects: [roadmap, sideProject] })} />);

    const tree = await screen.findByRole("tree", { name: "My work, projects, and repositories" });
    const acme = within(tree).getByRole("treeitem", { name: "acme" });
    expect(within(acme).getByRole("treeitem", { name: /Roadmap/ })).toHaveTextContent("work");
    const labs = within(tree).getByRole("treeitem", { name: "alice-labs" });
    expect(within(labs).getByRole("treeitem", { name: /Side project/ })).toHaveTextContent("personal");
  });

  it("selects the first project, and another on click", async () => {
    const user = userEvent.setup();
    render(<App api={fakeApi({ onboarding: null, all: false, projects: [roadmap, sideProject] })} />);

    const first = await screen.findByRole("treeitem", { name: /Roadmap/ });
    expect(first).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Roadmap");

    await user.click(screen.getByRole("treeitem", { name: /Side project/ }));

    expect(screen.getByRole("treeitem", { name: /Side project/ })).toHaveAttribute("aria-selected", "true");
    expect(first).toHaveAttribute("aria-selected", "false");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Side project");
  });

  it("shows why a project could not be read", async () => {
    render(<App api={fakeApi({ onboarding: null, all: false, projects: [{ ...roadmap, error: "rate limited" }] })} />);

    expect(await screen.findByRole("treeitem", { name: /Roadmap/ })).toHaveTextContent("rate limited");
  });

  it("says there are no pinned projects yet and how to pin one", async () => {
    render(<App api={fakeApi({ onboarding: null, all: false, projects: null })} />);

    expect(await screen.findByText(/No pinned projects/)).toBeInTheDocument();
    expect(screen.getByText("moonlink project pin <owner>/<number>")).toBeInTheDocument();
  });

  it("reports a failed load and retries it", async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    api.Sidebar.mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce({ onboarding: null, all: false, projects: [roadmap], repos: [], myWorkProblems: [] });
    render(<App api={api} />);

    expect(await screen.findByRole("alert")).toHaveTextContent("boom");
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(await screen.findByRole("treeitem", { name: /Roadmap/ })).toBeInTheDocument();
    expect(api.Sidebar).toHaveBeenCalledTimes(2);
  });
});

describe("onboarding", () => {
  it.each([
    ["gh-missing", "Install the GitHub CLI"],
    ["gh-login", "Log in to GitHub"],
    ["no-profile", "Set up a profile"],
  ])("for %s, says what is missing and points to moonlink setup", async (reason, heading) => {
    render(<App api={fakeApi({ onboarding: { reason, detail: "what MoonLink found" }, all: false, projects: [] })} />);

    expect(await screen.findByRole("heading", { name: heading })).toBeInTheDocument();
    expect(screen.getByText("moonlink setup")).toBeInTheDocument();
    expect(screen.getByText("what MoonLink found")).toBeInTheDocument();
    expect(screen.queryByRole("tree")).not.toBeInTheDocument();
  });

  it("checks again after the user ran setup", async () => {
    const user = userEvent.setup();
    const api = fakeApi(
      { onboarding: { reason: "gh-login", detail: "" }, all: false, projects: [] },
      { onboarding: null, all: false, projects: [roadmap] },
    );
    render(<App api={api} />);

    await user.click(await screen.findByRole("button", { name: "Check again" }));

    expect(await screen.findByRole("treeitem", { name: /Roadmap/ })).toBeInTheDocument();
  });
});
describe("remembered state", () => {
  it("opens on the project selected when the app last closed", async () => {
    render(<App api={remembering({ source: { kind: "project", ref: "alice-labs/3" }, tab: "", panes: {} }, { onboarding: null, all: false, projects: [roadmap, sideProject] })} />);

    expect(await screen.findByRole("treeitem", { name: /Side project/ })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Side project");
  });

  it("selects the first project when the remembered one is no longer pinned", async () => {
    render(<App api={remembering({ source: { kind: "project", ref: "gone/1" }, tab: "", panes: {} }, { onboarding: null, all: false, projects: [roadmap, sideProject] })} />);

    expect(await screen.findByRole("treeitem", { name: /Roadmap/ })).toHaveAttribute("aria-selected", "true");
  });

  it("remembers a selected project, keeping the tab and pane sizes", async () => {
    const user = userEvent.setup();
    const api = remembering({ source: { kind: "project", ref: "acme/12" }, tab: "prs", panes: { sidebar: 300 } }, { onboarding: null, all: false, projects: [roadmap, sideProject] });
    render(<App api={api} />);

    await user.click(await screen.findByRole("treeitem", { name: /Side project/ }));

    expect(api.SaveUIState).toHaveBeenLastCalledWith({ source: { kind: "project", ref: "alice-labs/3" }, tab: "prs", panes: { sidebar: 300 } });
  });

  it("opens on the Tab selected when the app last closed, and remembers a switch", async () => {
    const user = userEvent.setup();
    const api = remembering({ source: { kind: "project", ref: "acme/12" }, tab: "today", panes: {} }, { onboarding: null, all: false, projects: [roadmap] });
    render(<App api={api} />);

    expect(await screen.findByRole("tab", { name: "Today" })).toHaveAttribute("aria-selected", "true");

    await user.click(screen.getByRole("tab", { name: "Issues" }));

    expect(screen.getByRole("tab", { name: "Issues" })).toHaveAttribute("aria-selected", "true");
    expect(api.SaveUIState).toHaveBeenLastCalledWith({ source: { kind: "project", ref: "acme/12" }, tab: "issues", panes: {} });
  });

  it("opens with the sidebar width it had", async () => {
    render(<App api={remembering({ source: { kind: "", ref: "" }, tab: "", panes: { sidebar: 320 } }, { onboarding: null, all: false, projects: [roadmap] })} />);

    expect(await screen.findByRole("separator", { name: "Resize the sidebar" })).toHaveAttribute("aria-valuenow", "320");
    expect(screen.getByRole("navigation", { name: "Sidebar" })).toHaveStyle({ width: "320px" });
  });

  it("resizes the sidebar from the keyboard and remembers its width", async () => {
    const user = userEvent.setup();
    const api = remembering({ source: { kind: "project", ref: "acme/12" }, tab: "", panes: {} }, { onboarding: null, all: false, projects: [roadmap] });
    render(<App api={api} />);
    const handle = await screen.findByRole("separator", { name: "Resize the sidebar" });
    expect(handle).toHaveAttribute("aria-valuenow", "240");

    handle.focus();
    await user.keyboard("{ArrowRight}{ArrowRight}{ArrowLeft}{ArrowRight}");

    expect(handle).toHaveAttribute("aria-valuenow", "272");
    expect(screen.getByRole("navigation", { name: "Sidebar" })).toHaveStyle({ width: "272px" });
    expect(api.SaveUIState).toHaveBeenLastCalledWith({ source: { kind: "project", ref: "acme/12" }, tab: "", panes: { sidebar: 272 } });
  });

  it("resizes the sidebar by dragging its edge", async () => {
    const user = userEvent.setup();
    const api = remembering({ source: { kind: "project", ref: "acme/12" }, tab: "", panes: {} }, { onboarding: null, all: false, projects: [roadmap] });
    render(<App api={api} />);
    const handle = await screen.findByRole("separator", { name: "Resize the sidebar" });

    await user.pointer([
      { keys: "[MouseLeft>]", target: handle, coords: { clientX: 240 } },
      { target: handle, coords: { clientX: 300 } },
      { keys: "[/MouseLeft]", target: handle, coords: { clientX: 300 } },
    ]);

    expect(handle).toHaveAttribute("aria-valuenow", "300");
    expect(api.SaveUIState).toHaveBeenCalledTimes(1);
    expect(api.SaveUIState).toHaveBeenLastCalledWith({ source: { kind: "project", ref: "acme/12" }, tab: "", panes: { sidebar: 300 } });
  });

  it("keeps the sidebar between its minimum and maximum widths", async () => {
    const user = userEvent.setup();
    render(<App api={remembering({ source: { kind: "", ref: "" }, tab: "", panes: { sidebar: 5000 } }, { onboarding: null, all: false, projects: [roadmap] })} />);
    const handle = await screen.findByRole("separator", { name: "Resize the sidebar" });
    expect(handle).toHaveAttribute("aria-valuenow", "480");

    handle.focus();
    await user.keyboard("{Home}");

    expect(handle).toHaveAttribute("aria-valuenow", "180");
  });

  it("opens with the list width it had, beside the detail Pane", async () => {
    render(<App api={remembering({ source: { kind: "", ref: "" }, tab: "", panes: { sidebar: 300, list: 600 } }, { onboarding: null, all: false, projects: [roadmap] })} />);

    expect(await screen.findByRole("separator", { name: "Resize the list" })).toHaveAttribute("aria-valuenow", "600");
    expect(screen.getByRole("main", { name: "List" })).toHaveStyle({ width: "600px" });
  });

  it("resizes the list from the keyboard and remembers its width with the sidebar's", async () => {
    const user = userEvent.setup();
    const api = remembering({ source: { kind: "project", ref: "acme/12" }, tab: "", panes: { sidebar: 300 } }, { onboarding: null, all: false, projects: [roadmap] });
    render(<App api={api} />);
    const handle = await screen.findByRole("separator", { name: "Resize the list" });
    expect(handle).toHaveAttribute("aria-valuenow", "520");

    handle.focus();
    await user.keyboard("{ArrowLeft}{ArrowLeft}");

    expect(handle).toHaveAttribute("aria-valuenow", "488");
    expect(screen.getByRole("main", { name: "List" })).toHaveStyle({ width: "488px" });
    expect(api.SaveUIState).toHaveBeenLastCalledWith({ source: { kind: "project", ref: "acme/12" }, tab: "", panes: { sidebar: 300, list: 488 } });
    await user.keyboard("{End}");
    expect(handle).toHaveAttribute("aria-valuenow", "900");
  });

  it("opens with the defaults when the remembered state cannot be read", async () => {
    const api = fakeApi({ onboarding: null, all: false, projects: [roadmap, sideProject] });
    api.UIState.mockRejectedValue(new Error("unreadable"));
    render(<App api={api} />);

    expect(await screen.findByRole("treeitem", { name: /Roadmap/ })).toHaveAttribute("aria-selected", "true");
  });
});