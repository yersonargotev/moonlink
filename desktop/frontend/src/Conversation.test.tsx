import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import App from "./App";
import { fakeApi, type ScriptedSidebar } from "./fakeApi";
import type { Conversation, IssueList, Message, PinnedProject, Source } from "./api";

const roadmap: PinnedProject = {
  ref: "acme/12", owner: "acme", number: 12, title: "Roadmap", url: "https://github.com/orgs/acme/projects/12",
  profile: "work", repos: [],
};
const sidebar: ScriptedSidebar = { onboarding: null, all: true, projects: [roadmap] };

const issues = (source: Source, repo: string, all: boolean): IssueList => ({
  source, repo, all, shown: 2, total: 2, cut: "", statusFields: {}, repositories: [],
  rows: [
    { ref: "acme/web#18", repo: "acme/web", number: 18, title: "Fix login", url: "https://github.com/acme/web/issues/18",
      state: "open", project: "acme/12", profile: "", status: "", statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1,
      children: false, updatedAt: "" },
    { ref: "acme/web#30", repo: "acme/web", number: 30, title: "Dark mode", url: "https://github.com/acme/web/issues/30",
      state: "open", project: "acme/12", profile: "", status: "", statusGroup: "", assignees: [], labels: [], parent: "", subIssues: null, depth: 0, up: -1,
      children: false, updatedAt: "" },
  ],
});

function message(fields: Partial<Message>): Message {
  return { id: "", author: "", association: "", createdAt: "", edited: false, bodyHTML: "", url: "", hidden: false,
    hiddenLabel: "", reactions: "", review: "", reviewThreads: [], ...fields };
}

// acme/web#18's conversation as internal/desktop's Conversation serves it.
const fixLogin: Conversation = {
  ref: "acme/web#18", title: "Fix login", url: "https://github.com/acme/web/issues/18",
  description: message({ id: "I_1", author: "bob", association: "member", edited: true, reactions: "👍 3",
    bodyHTML: '<p dir="auto">Login <strong>fails</strong>. See <a href="https://example.com/logs">the logs</a>.</p>' +
      '<table><thead><tr><th>Browser</th></tr></thead><tbody><tr><td>Safari</td></tr></tbody></table>' }),
  entries: [
    message({ id: "IC_1", author: "alice", association: "owner", bodyHTML: '<p dir="auto">On it</p>' }),
    message({ id: "IC_2", author: "eve", bodyHTML: '<p dir="auto">Buy now</p>', hidden: true, hiddenLabel: "hidden: spam" }),
    message({ id: "IC_3", author: "carol", bodyHTML: '<p dir="auto">Fixed in <a href="https://github.com/acme/web/pull/21">#21</a></p>' }),
  ],
  pullRequests: [{ ref: "acme/web#21", title: "Fix login redirect", url: "https://github.com/acme/web/pull/21", state: "open" }],
};

async function openFixLogin(conversation: (source: Source, ref: string) => Conversation = () => fixLogin) {
  const user = userEvent.setup();
  const api = fakeApi([sidebar], issues, undefined, async (source, ref) => conversation(source, ref));
  render(<App api={api} />);
  await user.click(await screen.findByRole("treeitem", { name: "#18 Fix login" }));
  const pane = screen.getByRole("complementary", { name: "Detail" });
  await within(pane).findByRole("heading", { name: "Fix login" });
  return { user, api, pane };
}

describe("Conversation in the detail Pane", () => {
  it("shows the selected issue's description and entries in order, rendered from GitHub's HTML", async () => {
    const { api, pane } = await openFixLogin();

    expect(api.Conversation).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#18");
    expect(screen.getByRole("treeitem", { name: "#18 Fix login" })).toHaveAttribute("aria-selected", "true");
    const entries = within(within(pane).getByRole("feed", { name: "Conversation" })).getAllByRole("article");
    expect(entries.map((e) => e.getAttribute("aria-label"))).toEqual(["bob", "alice", "eve", "carol"]);
    expect(entries[0]).toHaveTextContent("member");
    expect(entries[0]).toHaveTextContent("edited");
    expect(entries[0]).toHaveTextContent("👍 3");
    expect(within(entries[0]).getByText("fails").tagName).toBe("STRONG");
    expect(within(entries[0]).getByRole("table")).toHaveTextContent("Safari");
    expect(entries[1]).toHaveTextContent("On it");
  });

  it("says when the description is empty", async () => {
    const { pane } = await openFixLogin(() => ({ ...fixLogin, description: message({ author: "bob" }) }));

    expect(within(pane).getByText("No description provided.")).toBeInTheDocument();
  });

  it("sanitizes the HTML: no scripts, event handlers, javascript: links, frames, or forms", async () => {
    const hostile =
      '<p>safe</p><script>window.pwned = 1</script><img src="x" onerror="window.pwned = 2">' +
      '<a href="javascript:window.pwned = 3">click</a><iframe src="https://evil.example"></iframe>' +
      '<form action="https://evil.example"><input name="q"></form><svg><script>window.pwned = 4</script></svg>' +
      '<div style="background:url(x)" onclick="window.pwned = 5">styled</div>';
    const { pane } = await openFixLogin(() => ({ ...fixLogin, description: message({ author: "bob", bodyHTML: hostile }) }));

    const body = within(pane).getAllByRole("article")[0];
    expect(body).toHaveTextContent("safe");
    expect(body.querySelector("script, iframe, form, [onerror], [onclick]")).toBeNull();
    expect(within(body).getByText("click")).not.toHaveAttribute("href", expect.stringMatching(/javascript/i));
    expect((window as unknown as { pwned?: number }).pwned).toBeUndefined();
  });

  it("folds a hidden message and expands it on demand", async () => {
    const { user, pane } = await openFixLogin();

    const hidden = within(pane).getByRole("article", { name: "eve" });
    const fold = within(hidden).getByRole("button", { name: /hidden: spam · eve/ });
    expect(fold).toHaveAttribute("aria-expanded", "false");
    expect(hidden).not.toHaveTextContent("Buy now");

    await user.click(fold);

    expect(fold).toHaveAttribute("aria-expanded", "true");
    expect(hidden).toHaveTextContent("Buy now");
  });

  it("opens every link in the default browser and never navigates the app", async () => {
    const { api, pane } = await openFixLogin(() => ({
      ...fixLogin,
      description: message({ author: "bob", bodyHTML: '<a href="https://example.com/logs">logs</a> <a href="#top">top</a>' }),
    }));

    const logs = within(pane).getByRole("link", { name: "logs" });
    expect(fireEvent.click(logs)).toBe(false); // the click's default, navigating, was prevented
    expect(api.OpenURL).toHaveBeenLastCalledWith("https://example.com/logs");

    expect(fireEvent.click(within(pane).getByRole("link", { name: "top" }))).toBe(false);
    expect(api.OpenURL).toHaveBeenCalledTimes(1);
  });

  it("shows the related pull requests, which open in the browser", async () => {
    const { user, api, pane } = await openFixLogin();

    const prs = within(pane).getByRole("list", { name: "Pull requests" });
    const pr = within(prs).getByRole("listitem");
    expect(pr).toHaveTextContent("#21");
    expect(pr).toHaveTextContent("Fix login redirect");
    expect(pr).toHaveTextContent("open");

    await user.click(within(pr).getByRole("link", { name: /#21/ }));

    expect(api.OpenURL).toHaveBeenLastCalledWith("https://github.com/acme/web/pull/21");
  });

  it("follows the selection to another issue", async () => {
    const other: Conversation = { ...fixLogin, ref: "acme/web#30", title: "Dark mode", entries: [], pullRequests: [] };
    const { user, api, pane } = await openFixLogin((_, ref) => (ref === "acme/web#30" ? other : fixLogin));

    await user.click(screen.getByRole("treeitem", { name: "#30 Dark mode" }));

    expect(await within(pane).findByRole("heading", { name: "Dark mode" })).toBeInTheDocument();
    expect(api.Conversation).toHaveBeenLastCalledWith({ kind: "project", ref: "acme/12" }, "acme/web#30");
    expect(within(pane).queryByRole("list", { name: "Pull requests" })).not.toBeInTheDocument();
  });

  it("says why a conversation could not be read", async () => {
    const user = userEvent.setup();
    const api = fakeApi([sidebar], issues, undefined, async () => {
      throw new Error("read the conversation of acme/web#18 (profile work): rate limited");
    });
    render(<App api={api} />);

    await user.click(await screen.findByRole("treeitem", { name: "#18 Fix login" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("rate limited");
  });
});
