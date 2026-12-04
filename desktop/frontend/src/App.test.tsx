import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import App from "./App";
import type { Api } from "./api";
import type { PinnedProject, Sidebar } from "./api";

// fakeApi is a typed fake of the generated bindings: each method resolves
// what the test scripts, and records its calls (vi.fn).
function fakeApi(...sidebars: Sidebar[]) {
  const sidebar = vi.fn<Api["Sidebar"]>();
  for (const s of sidebars) sidebar.mockResolvedValueOnce(s);
  return { Sidebar: sidebar } satisfies Api;
}

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap",
  url: "https://github.com/orgs/acme/projects/12", profile: "work",
};
const sideProject: PinnedProject = {
  ref: "alice-labs/3", owner: "alice-labs", number: 3, title: "Side project",
  url: "https://github.com/orgs/alice-labs/projects/3", profile: "personal",
};

describe("sidebar", () => {
  it("lists the pinned projects under their owners, with the profile that reads each", async () => {
    render(<App api={fakeApi({ onboarding: null, projects: [roadmap, sideProject] })} />);

    const tree = await screen.findByRole("tree", { name: "Pinned projects" });
    const acme = within(tree).getByRole("treeitem", { name: "acme" });
    expect(within(acme).getByRole("treeitem", { name: /Roadmap/ })).toHaveTextContent("work");
    const labs = within(tree).getByRole("treeitem", { name: "alice-labs" });
    expect(within(labs).getByRole("treeitem", { name: /Side project/ })).toHaveTextContent("personal");
  });

  it("selects the first project, and another on click", async () => {
    const user = userEvent.setup();
    render(<App api={fakeApi({ onboarding: null, projects: [roadmap, sideProject] })} />);

    const first = await screen.findByRole("treeitem", { name: /Roadmap/ });
    expect(first).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Roadmap");

    await user.click(screen.getByRole("treeitem", { name: /Side project/ }));

    expect(screen.getByRole("treeitem", { name: /Side project/ })).toHaveAttribute("aria-selected", "true");
    expect(first).toHaveAttribute("aria-selected", "false");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Side project");
  });

  it("shows why a project could not be read", async () => {
    render(<App api={fakeApi({ onboarding: null, projects: [{ ...roadmap, error: "rate limited" }] })} />);

    expect(await screen.findByRole("treeitem", { name: /Roadmap/ })).toHaveTextContent("rate limited");
  });

  it("says there are no pinned projects yet and how to pin one", async () => {
    render(<App api={fakeApi({ onboarding: null, projects: null })} />);

    expect(await screen.findByText(/No pinned projects/)).toBeInTheDocument();
    expect(screen.getByText("moonlink project pin <owner>/<number>")).toBeInTheDocument();
  });

  it("reports a failed load and retries it", async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    api.Sidebar.mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce({ onboarding: null, projects: [roadmap] });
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
    render(<App api={fakeApi({ onboarding: { reason, detail: "what MoonLink found" }, projects: [] })} />);

    expect(await screen.findByRole("heading", { name: heading })).toBeInTheDocument();
    expect(screen.getByText("moonlink setup")).toBeInTheDocument();
    expect(screen.getByText("what MoonLink found")).toBeInTheDocument();
    expect(screen.queryByRole("tree")).not.toBeInTheDocument();
  });

  it("checks again after the user ran setup", async () => {
    const user = userEvent.setup();
    const api = fakeApi(
      { onboarding: { reason: "gh-login", detail: "" }, projects: [] },
      { onboarding: null, projects: [roadmap] },
    );
    render(<App api={api} />);

    await user.click(await screen.findByRole("button", { name: "Check again" }));

    expect(await screen.findByRole("treeitem", { name: /Roadmap/ })).toBeInTheDocument();
  });
});
