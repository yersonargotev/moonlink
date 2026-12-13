import { act, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "./App";
import { fakeApi } from "./fakeApi";
import type { PinnedProject, Sidebar } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap",
  url: "https://github.com/orgs/acme/projects/12", profile: "work", repos: [], problem: null,
};
const sidebar = (over: Partial<Sidebar> = {}): Sidebar => ({
  onboarding: null, all: false, projects: [roadmap], repos: [], myWorkProblems: [], updatedAt: "2026-01-05T09:00:00Z", refreshMinutes: 5, ...over,
});

/** A promise the test resolves when it chooses. */
function deferred<T>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => ((resolve = res), (reject = rej)));
  return { promise, resolve, reject };
}

async function shown(api: ReturnType<typeof fakeApi>) {
  render(<App api={api} />);
  await screen.findByText("No issues");
  expect(api.Sidebar).toHaveBeenCalledTimes(1);
}

afterEach(() => {
  vi.useRealTimers();
});

describe("refresh", () => {
  it("refreshes on ⌘R, keeping the list while it runs and saying so", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar()]);
    await shown(api);
    expect(screen.getByRole("status")).toHaveTextContent(/Updated \d\d:\d\d/);
    const next = deferred<Sidebar>();
    api.Sidebar.mockReturnValueOnce(next.promise);

    await user.keyboard("{Meta>}r{/Meta}");

    expect(api.Sidebar).toHaveBeenCalledTimes(2);
    expect(screen.getByRole("status")).toHaveTextContent("Refreshing");
    expect(screen.getByText("No issues")).toBeInTheDocument(); // the list, not "Loading issues…"
    await act(async () => next.resolve(sidebar({ updatedAt: "2026-01-05T09:05:00Z" })));
    expect(screen.getByRole("status")).toHaveTextContent(/Updated \d\d:\d\d/);
    expect(api.Issues).toHaveBeenCalledTimes(2); // the list reads the refreshed board
  });

  it("refreshes from the menu's View → Refresh", async () => {
    const api = fakeApi([sidebar()]);
    await shown(api);

    await act(async () => api.menuRefresh());

    expect(api.Sidebar).toHaveBeenCalledTimes(2);
  });

  it("refreshes when the window regains focus", async () => {
    const api = fakeApi([sidebar()]);
    await shown(api);

    await act(async () => fireEvent.focus(window));

    expect(api.Sidebar).toHaveBeenCalledTimes(2);
  });

  it("asks once while a refresh runs", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar()]);
    await shown(api);
    const next = deferred<Sidebar>();
    api.Sidebar.mockReturnValueOnce(next.promise);

    await user.keyboard("{Meta>}r{/Meta}");
    await user.keyboard("{Meta>}r{/Meta}");
    await act(async () => fireEvent.focus(window));

    expect(api.Sidebar).toHaveBeenCalledTimes(2);
    await act(async () => next.resolve(sidebar()));
  });

  it("refreshes every refreshMinutes while the window is visible", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const api = fakeApi([sidebar({ refreshMinutes: 5 })]);
    await shown(api);

    await act(async () => vi.advanceTimersByTime(5 * 60_000 - 1));
    expect(api.Sidebar).toHaveBeenCalledTimes(1);
    await act(async () => vi.advanceTimersByTime(1));
    expect(api.Sidebar).toHaveBeenCalledTimes(2);

    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    await act(async () => vi.advanceTimersByTime(5 * 60_000));
    expect(api.Sidebar).toHaveBeenCalledTimes(2);
    visibility.mockRestore();
  });

  it("refreshes Today on the Today tab", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar()]);
    await shown(api);
    await user.click(screen.getByRole("tab", { name: "Today" }));
    await screen.findByRole("heading", { name: "In progress (0)" });
    expect(api.Today).toHaveBeenCalledTimes(1);

    await user.keyboard("{Meta>}r{/Meta}");

    expect(api.Today).toHaveBeenCalledTimes(2);
    expect(screen.getByRole("heading", { name: "In progress (0)" })).toBeInTheDocument(); // kept, not "Loading"
  });

  it("refreshes the PRs tab on the PRs tab", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar()]);
    await shown(api);
    await user.click(screen.getByRole("tab", { name: "PRs" }));
    await screen.findByText("No pull requests");
    expect(api.PullRequests).toHaveBeenCalledTimes(1);

    await user.keyboard("{Meta>}r{/Meta}");

    expect(api.PullRequests).toHaveBeenCalledTimes(2);
    expect(screen.getByText("No pull requests")).toBeInTheDocument(); // kept, not "Loading"
  });

  it("keeps the scope the user chose", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar({ all: false })]);
    await shown(api);
    await user.click(screen.getByRole("radio", { name: "All" }));

    await user.keyboard("{Meta>}r{/Meta}");

    expect(screen.getByRole("radio", { name: "All" })).toBeChecked();
    expect(api.Issues).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "", true);
  });
});

describe("refresh problems", () => {
  it.each([
    ["offline", "MoonLink cannot reach github.com. Check your connection, then try again."],
    ["rate-limit", "GitHub's rate limit for profile work is used up. Try again in a few minutes."],
  ])("says %s clearly and retries", async (kind, message) => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar({ projects: [{ ...roadmap, error: "raw", problem: { kind, message } }] }), sidebar()]);
    render(<App api={api} />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(message);
    await user.click(within(alert).getByRole("button", { name: "Try again" }));

    expect(api.Sidebar).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("names the profile whose gh login expired and the command that fixes it", async () => {
    const message = "The gh login of profile work (alice-acme on github.com) is no longer valid. Log in again, then try again.";
    const api = fakeApi([sidebar({ projects: [{ ...roadmap, error: "HTTP 401", problem: { kind: "auth", message, command: "gh auth login -h github.com" } }] })]);
    render(<App api={api} />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(message);
    expect(within(alert).getByText("gh auth login -h github.com")).toBeInTheDocument();
    expect(within(alert).getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("counts the other projects that failed", async () => {
    const other = { ...roadmap, ref: "acme/13", title: "Other", error: "x", problem: { kind: "other", message: "MoonLink could not read Other." } };
    const api = fakeApi([sidebar({ projects: [{ ...roadmap, error: "x", problem: { kind: "offline", message: "MoonLink cannot reach github.com." } }, other] })]);
    render(<App api={api} />);

    expect(await screen.findByRole("alert")).toHaveTextContent("MoonLink cannot reach github.com. (and 1 more)");
  });

  it("says when the refresh could not save its cache, keeping the board", async () => {
    const api = fakeApi([sidebar({ saveError: "save cache: open snapshot.json: permission denied" })]);
    render(<App api={api} />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("MoonLink could not refresh: save cache: open snapshot.json: permission denied");
    expect(await screen.findByText("No issues")).toBeInTheDocument();
  });

  it("keeps the board when a refresh itself fails, and says so", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar()]);
    await shown(api);
    api.Sidebar.mockRejectedValueOnce(new Error("boom"));

    await user.keyboard("{Meta>}r{/Meta}");

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("MoonLink could not refresh: boom");
    expect(screen.getByText("No issues")).toBeInTheDocument(); // the list, not "Loading issues…"
    await user.click(within(alert).getByRole("button", { name: "Try again" }));
    expect(api.Sidebar).toHaveBeenCalledTimes(3);
  });
});
