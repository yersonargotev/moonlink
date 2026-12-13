import { useEffect, useRef, useState } from "react";
import type { Api, NewIssue, Source, UIState } from "./api";
import CommandPalette, { type Command } from "./CommandPalette";
import Conversation from "./Conversation";
import DetailHeader from "./DetailHeader";
import ItemActions, { Composer } from "./ItemActions";
import RefreshState, { RefreshProblem } from "./RefreshState";
import IssueList from "./IssueList";
import LinkPicker from "./LinkPicker";
import NewIssueForm from "./NewIssueForm";
import { openLinksOutside } from "./links";
import { searchedIssues, searchedPulls, searchedToday } from "./search";
import Onboarding from "./Onboarding";
import PaneResizer from "./PaneResizer";
import PullList from "./PullList";
import Sidebar, { type Selection } from "./Sidebar";
import { myWork, projectSource, repoSource, sameSource, sourceKey } from "./sources";
import TodayList from "./TodayList";
import { useLists } from "./useLists";
import { useRefresh } from "./useRefresh";
import { isTab, tabs, type Tab } from "./tabs";

/** The Tab each of ⌘1, ⌘2, and ⌘3 shows, as 1, 2, and 3 do in the TUI. */
const tabKeys: Record<string, Tab> = Object.fromEntries(tabs.map((t, i) => [String(i + 1), t.tab]));

const none: ReadonlySet<string> = new Set();

/** editable reports whether keys typed at target are text, or a choice, rather than commands. */
function editable(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName);
}

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/** toggled is set with key added or removed. */
function toggled(set: ReadonlySet<string>, key: string, add: boolean): Set<string> {
  const next = new Set(set);
  if (add) next.add(key);
  else next.delete(key);
  return next;
}

/** The sidebar Pane's width in pixels: by default, and its limits. */
const sidebarWidth = { initial: 240, min: 180, max: 480 };
/** The list Pane's width in pixels: by default, and its limits; the detail Pane takes the rest. */
const listWidth = { initial: 520, min: 300, max: 900 };

/**
 * The window: onboarding until MoonLink can work, then the Panes. It opens
 * where the user left it: the selected Source (My work, a pinned project,
 * or a pinned repository), Tab, and Pane sizes are remembered through the
 * service (Application Support/MoonLink). The first time, it opens on the
 * first pinned project, or on My work when none is pinned, as the TUI does.
 */
export default function App({ api }: { api: Api }) {
  const [ui, setUi] = useState<UIState>({ source: { kind: "", ref: "" }, tab: "", panes: {} });
  // The Pane widths while a resize runs, before they are remembered.
  const [width, setWidth] = useState<number>();
  const [listResize, setListResize] = useState<number>();
  const [selection, setSelection] = useState<Selection>();
  const [all, setAll] = useState(false);
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  // Per Source (by sourceKey), the issues collapsed over their sub-issues, for the session.
  const [collapsed, setCollapsed] = useState<ReadonlyMap<string, ReadonlySet<string>>>(new Map());
  // Per item Tab, the item whose conversation the detail Pane shows, and the Source (by sourceKey) it was selected in.
  const [open, setOpen] = useState<Partial<Record<Tab, { source: string; ref: string }>>>({});
  // The outcome of the last write, as the TUI's status line reports it.
  const [notice, setNotice] = useState<{ error: boolean; text: string }>();
  // Bumped after each write, to read the lists again with its local edit.
  const [written, setWritten] = useState(0);
  // Bumped after each comment, to read the open conversation again.
  const [commented, setCommented] = useState(0);
  const [creating, setCreating] = useState(false);
  // The list search (⌘F), shared by the Tabs as the TUI's filter is; open while its field shows.
  const [query, setQuery] = useState("");
  const [searching, setSearching] = useState(false);
  const searchField = useRef<HTMLInputElement>(null);
  // The ⌘K command palette, and the items of every pinned project it reaches, read when it opens.
  const [palette, setPalette] = useState(false);
  const [paletteItems, setPaletteItems] = useState<Command[]>([]);
  // The link picker (the TUI's L), open over the current project.
  const [linking, setLinking] = useState(false);
  // The item whose copy menu (the TUI's y) is open: it closes when another item opens.
  const [copying, setCopying] = useState<string>();
  const { load, refreshing, refreshError, refreshed, refresh } = useRefresh(api, setAll);

  useEffect(() => {
    api.UIState().then(
      (u) => setUi({ ...u, panes: u.panes ?? {} }),
      () => {}, // an unreadable state opens with the defaults
    );
  }, [api]);
  const remember = (next: UIState) => {
    setUi(next);
    api.SaveUIState(next).catch(() => {}); // losing it only costs the next launch its place
  };
  const tab: Tab = isTab(ui.tab) ? ui.tab : "issues"; // a state file may hold anything
  const setTab = (t: Tab) => {
    if (t !== tab) remember({ ...ui, tab: t });
  };

  // The window's keys and the View menu's Tabs, handled with this render's state.
  const keys = useRef<{ down(e: KeyboardEvent): void; tab(t: Tab): void }>(null);
  useEffect(() => {
    const down = (e: KeyboardEvent) => keys.current?.down(e);
    window.addEventListener("keydown", down);
    const off = api.onTab((t) => keys.current?.tab(t));
    return () => {
      window.removeEventListener("keydown", down);
      off();
    };
  }, [api]);
  const sidebarPane = useRef<HTMLElement>(null);
  const listPane = useRef<HTMLElement>(null);
  const detailPane = useRef<HTMLElement>(null);
  keys.current = {
    down(e) {
      if (e.defaultPrevented) return; // a Pane's own keys took it
      const command = (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey;
      if (command && tabKeys[e.key]) {
        e.preventDefault();
        setTab(tabKeys[e.key]);
        return;
      }
      if (e.key === "F6" && !e.metaKey && !e.ctrlKey && !e.altKey) {
        e.preventDefault();
        cyclePanes(e.shiftKey ? -1 : 1);
        return;
      }
      if (command && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openPalette();
        return;
      }
      if (command && e.key.toLowerCase() === "f") {
        e.preventDefault();
        setSearching(true);
        searchField.current?.focus();
        return;
      }
      if (e.metaKey || e.ctrlKey || e.altKey || editable(e.target)) return;
      const target = e.target instanceof Element ? e.target : null;
      if (target?.closest(".sidebar")) return; // the sidebar's tree moves itself
      if (target && detailPane.current?.contains(target)) {
        if (e.key === "Escape") {
          e.preventDefault();
          focusRow();
        } else if (e.key === "PageDown" || e.key === "PageUp") {
          // The feed's keys (WAI-ARIA feed): the next or previous article.
          e.preventDefault();
          const articles = Array.from(detailPane.current.querySelectorAll<HTMLElement>("[role=feed] > article"));
          const at = articles.findIndex((a) => a.contains(document.activeElement));
          articles[Math.max(0, Math.min(at < 0 ? 0 : at + (e.key === "PageDown" ? 1 : -1), articles.length - 1))]?.focus();
        }
        return;
      }
      listKey(e);
    },
    tab: setTab,
  };

  const loaded = load.state === "loaded" && !load.sidebar.onboarding ? load.sidebar : undefined;
  const projects = loaded?.projects ?? [];
  const repos = loaded?.repos ?? [];
  /** The sidebar's own Source for s, if the sidebar still has it: My work, or a project or repository still pinned. */
  const resolve = (s?: Source): Source | undefined => {
    const ref = s?.ref.toLowerCase();
    if (s?.kind === "my-work") return myWork;
    if (s?.kind === "project") return projects.filter((p) => p.ref.toLowerCase() === ref).map((p) => projectSource(p.ref))[0];
    if (s?.kind === "repo") return repos.filter((r) => r.repo.toLowerCase() === ref).map((r) => repoSource(r.repo))[0];
    return undefined;
  };
  // What the lists show: the selection, else the remembered one, else the first pinned project, else My work.
  const source = loaded && (resolve(selection?.source) ?? resolve(ui.source) ?? (projects[0] ? projectSource(projects[0].ref) : myWork));
  const current = source?.kind === "project" ? projects.find((p) => p.ref === source.ref) : undefined; // the current pinned project
  const currentRepo = source?.kind === "repo" ? repos.find((r) => r.repo === source.ref) : undefined;
  const narrow = current && selection && sameSource(selection.source, source) ? selection.repo : "";
  const currentKey = source ? sourceKey(source) : "";

  // The current project starts unfolded over its project repositories.
  const currentRef = current?.ref;
  useEffect(() => {
    if (currentRef) setExpanded((e) => (e.has(currentRef) ? e : toggled(e, currentRef, true)));
  }, [currentRef]);

  const { issues, setIssues, pulls, setPulls, today } = useLists(api, source, narrow, all, tab, refreshed, written, setSelection);

  /** The rows of the shown list, in order: those the folds and the search leave. */
  const rowsShown = () => Array.from(listPane.current?.querySelectorAll<HTMLElement>("[role=tabpanel] [data-row]") ?? []);
  /** Focuses the selected row of the shown list, or its first. */
  function focusRow() {
    const rows = rowsShown();
    (rows.find((r) => r.getAttribute("aria-selected") === "true") ?? rows[0])?.focus();
  }
  /** Opens the command palette and reads the items of every pinned project, in both scopes, for it. */
  function openPalette() {
    setPalette(true);
    setPaletteItems([]);
    void Promise.all(
      projects.flatMap((p) => [
        api.Issues(projectSource(p.ref), "", true).then(
          (l) => (l.rows ?? []).map((r) => item(p.ref, p.title, "issues", r)),
          () => [],
        ),
        api.PullRequests(projectSource(p.ref), "", true).then(
          (l) => (l.rows ?? []).map((r) => item(p.ref, p.title, "prs", r)),
          () => [],
        ),
      ]),
    ).then((lists) => setPaletteItems(lists.flat()));
  }
  /** A palette command that opens item row of project in Tab t. */
  function item(project: string, title: string, t: Tab, row: { ref: string; number: number; title: string; repo: string }): Command {
    return {
      id: `${t} ${row.ref}`,
      group: t === "issues" ? "Issue" : "Pull request",
      label: `#${row.number} ${row.title}`,
      hint: `${row.repo} · ${title || project}`,
      run: () => goTo(project, t, row.ref),
    };
  }
  /**
   * Selects project whole, shows Tab t, and opens item ref there, in a
   * list that shows it: the search is cleared, and the scope becomes All
   * when the mine scope hides it, as after creating an issue.
   */
  function goTo(project: string, t: Tab, ref: string) {
    const s = projectSource(project);
    setSelection({ source: s, repo: "" });
    setExpanded((e) => toggled(e, project, true));
    remember({ ...ui, source: s, tab: t });
    setOpen((o) => ({ ...o, [t]: { source: sourceKey(s), ref } }));
    setQuery("");
    setSearching(false);
    if (!all) {
      const mine = t === "issues" ? api.Issues(s, "", false) : api.PullRequests(s, "", false);
      mine.then((l) => !(l.rows ?? []).some((r) => r.ref === ref) && setAll(true), () => setAll(true));
    }
  }

  /** Focuses the next Pane (sidebar, list, detail) in direction by, wrapping around. */
  function cyclePanes(by: 1 | -1) {
    const panes = [sidebarPane.current, listPane.current, detailPane.current];
    const at = panes.findIndex((p) => p?.contains(document.activeElement));
    focusPane((at < 0 ? (by > 0 ? 0 : 2) : (at + by + 3) % 3) as 0 | 1 | 2);
  }
  /** Focuses Pane at: the sidebar's selected tree item, the list's selected row (or the Tab), or the detail. */
  function focusPane(next: 0 | 1 | 2) {
    if (next === 0) {
      const items = Array.from(sidebarPane.current?.querySelectorAll<HTMLElement>("[role=treeitem][tabindex]") ?? []);
      (items.find((i) => i.tabIndex === 0) ?? items[0])?.focus();
    } else if (next === 1) {
      if (rowsShown().length > 0) focusRow();
      else listPane.current?.querySelector<HTMLElement>("[role=tab][aria-selected=true]")?.focus();
    } else detailPane.current?.focus();
  }
  /** Moves to row: focuses it and, on an item Tab, opens it in the detail Pane. */
  function moveTo(row: HTMLElement | undefined) {
    if (!row) return;
    row.focus();
    if (tab !== "today") openItem(row.dataset.row!);
  }
  /**
   * The list's keys, as in the TUI: j/k and ↓/↑ move, Home/End jump, and on
   * the Issues tree l/→ unfolds a parent, h/← folds it or goes to the
   * parent; enter focuses the detail Pane.
   */
  function listKey(e: KeyboardEvent) {
    const rows = rowsShown();
    const at = rows.findIndex((r) => r === document.activeElement);
    const from = at >= 0 ? at : rows.findIndex((r) => r.getAttribute("aria-selected") === "true");
    const row = rows[from];
    const fold = row?.getAttribute("aria-expanded");
    switch (e.key) {
      case "j":
      case "ArrowDown":
        moveTo(rows[Math.min(from + 1, rows.length - 1)]);
        break;
      case "k":
      case "ArrowUp":
        moveTo(rows[Math.max(from - 1, 0)]);
        break;
      case "Home":
        moveTo(rows[0]);
        break;
      case "End":
        moveTo(rows.at(-1));
        break;
      case "l":
      case "ArrowRight":
        if (fold !== "false") return;
        foldIssue(row.dataset.row!, false);
        break;
      case "h":
      case "ArrowLeft":
        if (fold === "true") foldIssue(row.dataset.row!, true);
        else moveTo(rows.find((r) => r.dataset.row === row?.dataset.parent));
        break;
      case "L":
        if (current) setLinking(true);
        else setNotice({ error: false, text: "Select a project first" }); // as the TUI answers outside a pinned project
        break;
      case "y":
        if (!opened) return;
        setCopying(opened);
        break;
      case "Enter":
        if (!row || tab === "today") return;
        detailPane.current?.focus();
        break;
      default:
        return;
    }
    e.preventDefault();
  }
  /** Folds issue ref of the current Source over its sub-issues, or unfolds it. */
  function foldIssue(ref: string, fold: boolean) {
    if (!source) return;
    setCollapsed((c) => new Map(c).set(currentKey, toggled(c.get(currentKey) ?? none, ref, fold)));
  }

  /** Runs a write, reports its outcome, and reads the lists again; resolves whether it succeeded. */
  const write = async (run: () => Promise<string>): Promise<boolean> => {
    try {
      setNotice({ error: false, text: await run() });
      return true;
    } catch (err) {
      setNotice({ error: true, text: message(err) });
      return false;
    } finally {
      setWritten((n) => n + 1);
    }
  };

  if (load.state === "loaded" && load.sidebar.onboarding) {
    return <Onboarding onboarding={load.sidebar.onboarding} onCheckAgain={refresh} />;
  }

  // What the search leaves of each list; the tags count the matches, as the TUI's do.
  const issuesShown = issues.state === "loaded" ? searchedIssues(issues.list, query) : undefined;
  const pullsShownList = pulls.state === "loaded" ? searchedPulls(pulls.list, query) : undefined;
  const todayShownList = today.state === "loaded" ? searchedToday(today.list, query) : undefined;
  const closeSearch = () => {
    setQuery("");
    setSearching(false);
    setTimeout(focusRow); // once the whole list is back
  };

  const shownItem = tab === "today" ? undefined : open[tab];
  const opened = shownItem && shownItem.source === currentKey ? shownItem.ref : undefined;
  const openItem = (ref: string) => source && setOpen((o) => ({ ...o, [tab]: { source: currentKey, ref } }));
  const list = issues.state === "loaded" ? issues.list : undefined;
  const pullList = pulls.state === "loaded" ? pulls.list : undefined;
  // The open item's row, the pinned project whose Status it shows, and the Status options it can take there:
  // none for an item outside every pinned project, as a related pull request.
  const openPull = tab === "prs" ? pullList?.rows?.find((r) => r.ref === opened) : undefined;
  const openRow = tab === "prs" ? openPull : list?.rows?.find((r) => r.ref === opened);
  const openProject = (tab === "prs" ? (openPull?.inProject ? openPull.project : "") : openRow?.project) ?? "";
  const openStatuses = (openProject && (tab === "prs" ? pullList : list)?.statusFields?.[openProject]?.options) || [];
  // The Status shows at once; the list read after the write confirms or reverts it.
  const setStatus = (project: string, ref: string, status: string) => {
    // The new Status takes the color of the Today group it maps to in project.
    const patch = <R extends { ref: string; status: string; statusGroup: string }>(
      rows: R[] | null,
      fields: { [project: string]: { groups: { [status: string]: string | undefined } | null } | undefined } | null,
    ) => (rows ?? []).map((r) => (r.ref === ref ? { ...r, status, statusGroup: fields?.[project]?.groups?.[status] ?? "" } : r));
    setIssues((i) => (i.state === "loaded" ? { ...i, list: { ...i.list, rows: patch(i.list.rows, i.list.statusFields) } } : i));
    setPulls((p) => (p.state === "loaded" ? { ...p, list: { ...p.list, rows: patch(p.list.rows, p.list.statusFields) } } : p));
    void write(() => api.SetStatus(project, ref, status));
  };
  const create = async (from: Source, n: NewIssue) => {
    const created = await api.CreateIssue(from, n);
    setCreating(false);
    setNotice({ error: !!created.problem, text: created.message });
    if (!created.mine) setAll(true);
    if (narrow && narrow.toLowerCase() !== n.repo.toLowerCase()) setSelection({ source: from, repo: "" });
    setTab("issues");
    setOpen((o) => ({ ...o, issues: { source: sourceKey(from), ref: created.ref } }));
    setWritten((w) => w + 1);
    return created;
  };
  // The palette's commands: My work, the pinned projects and repositories, the Tabs and other actions, then the items.
  const commands: Command[] = [
    { id: "my-work", group: "Project", label: "My work", hint: "every profile's open items", run: () => select({ source: myWork, repo: "" }) },
    ...projects.map((p) => ({
      id: `project ${p.ref}`, group: "Project", label: p.title || p.ref, hint: `${p.ref} · ${p.profile}`,
      run: () => select({ source: projectSource(p.ref), repo: "" }),
    })),
    ...repos.map((r) => ({
      id: `repo ${r.repo}`, group: "Repository", label: r.repo, hint: r.profile,
      run: () => select({ source: repoSource(r.repo), repo: "" }),
    })),
    ...tabs.map((t, i) => ({
      id: `tab ${t.tab}`, group: "Action", label: `Show ${t.label}`, hint: `⌘${i + 1}`,
      run: () => setTab(t.tab),
    })),
    { id: "refresh", group: "Action", label: "Refresh", hint: "⌘R", run: refresh },
    { id: "search", group: "Action", label: "Search the list", hint: "⌘F", run: () => setSearching(true) },
    { id: "scope", group: "Action", label: all ? "Scope: show only mine" : "Scope: show all", run: () => setAll(!all) },
    ...(source && source.kind !== "my-work" && list ? [{ id: "new", group: "Action", label: "New issue", run: () => { setTab("issues"); setCreating(true); } }] : []),
    ...(current ? [{ id: "link", group: "Action", label: "Link repositories", hint: current.title, run: () => setLinking(true) }] : []),
    ...(source && opened
      ? [
          { id: "assign", group: "Action", label: `Assign me to ${opened}`, run: () => void write(() => api.Assign(source, opened)) },
          ...openStatuses.map((s) => ({
            id: `status ${s}`, group: "Action", label: `Set Status: ${s}`, hint: opened,
            run: () => setStatus(openProject, opened, s),
          })),
          { id: "copy", group: "Action", label: `Copy ${opened}…`, hint: "y", run: () => setCopying(opened) },
          { id: "comment", group: "Action", label: `Comment on ${opened}`,
            run: () => detailPane.current?.querySelector<HTMLElement>("textarea")?.focus() },
        ]
      : []),
    ...(source && opened
      ? [{ id: "browser", group: "Action", label: `Open ${opened} in the browser`,
          run: () => {
            const rows: { ref: string; url: string }[] = (tab === "prs" ? pullsShownList?.rows : issuesShown?.rows) ?? [];
            const url = rows.find((r) => r.ref === opened)?.url;
            if (url) void api.OpenURL(url);
          } }]
      : []),
    { id: "focus-sidebar", group: "Action", label: "Focus the sidebar", hint: "F6", run: () => focusPane(0) },
    { id: "focus-list", group: "Action", label: "Focus the list", hint: "F6", run: () => focusPane(1) },
    { id: "focus-detail", group: "Action", label: "Focus the detail", hint: "F6", run: () => focusPane(2) },
    ...paletteItems,
  ];
  const sidebar = Math.min(sidebarWidth.max, Math.max(sidebarWidth.min, width ?? ui.panes?.sidebar ?? sidebarWidth.initial));
  const listPx = Math.min(listWidth.max, Math.max(listWidth.min, listResize ?? ui.panes?.list ?? listWidth.initial));
  const select = (s: Selection) => {
    setSelection(s);
    if (!sameSource(s.source, ui.source)) remember({ ...ui, source: s.source });
    if (s.source.kind === "project" && !s.repo) setExpanded((e) => toggled(e, s.source.ref, true));
  };
  // The scope applies everywhere but My work's Issues and PRs, which are always mine, as in the TUI.
  const scoped = source?.kind !== "my-work" || tab === "today";
  const cut = tab === "issues" ? list?.cut : tab === "prs" ? pullList?.cut : "";

  return (
    <div className="window" onClickCapture={openLinksOutside(api)} onAuxClickCapture={openLinksOutside(api)}>
      <nav className="sidebar" aria-label="Sidebar" style={{ width: sidebar }} ref={sidebarPane}>
        <div className="titlebar" />
        {load.state === "loaded" && (
          <Sidebar
            projects={projects}
            repos={repos}
            selection={source && { source, repo: narrow }}
            onSelect={select}
            expanded={expanded}
            onFold={(ref, open) => setExpanded((e) => toggled(e, ref, open))}
            all={all}
            onScope={setAll}
            scoped={scoped}
          />
        )}
      </nav>
      <PaneResizer
        label="Resize the sidebar"
        width={sidebar}
        min={sidebarWidth.min}
        max={sidebarWidth.max}
        onResize={setWidth}
        onResized={(w) => remember({ ...ui, panes: { ...ui.panes, sidebar: w } })}
      />
      <main className="list" aria-label="List" ref={listPane} style={{ width: listPx }}>
        <div className="titlebar">
          <RefreshState refreshing={refreshing} updatedAt={load.state === "loaded" ? (load.sidebar.updatedAt ?? "") : ""} />
        </div>
        {load.state === "loaded" && <RefreshProblem error={refreshError ?? load.sidebar.saveError} sidebar={load.sidebar} onRetry={refresh} />}
        {load.state === "loading" && <p className="muted" aria-live="polite">Loading pinned projects…</p>}
        {load.state === "failed" && (
          <div role="alert" className="problem">
            <p>MoonLink could not load your pinned projects: {load.error}</p>
            <button type="button" onClick={refresh}>Try again</button>
          </div>
        )}
        {source && (
          <>
            <header className="list-head">
              {tab === "today" ? (
                <h1>{today.state === "loaded" ? `Today · since ${today.list.since}` : "Today"}</h1>
              ) : (
                <h1>
                  {current ? current.title || current.ref : currentRepo ? currentRepo.repo : "My work"}
                  {narrow && <span className="narrowing"> › {narrow}</span>}
                  {cut && <span className="cut muted"> · {cut}</span>}
                </h1>
              )}
              {tab === "prs" && pullsShownList && (
                <span className="tag muted">
                  {pullsShownList.all ? "all" : "mine"} {pullsShownList.shown}/{pullsShownList.total}
                </span>
              )}
              {tab === "issues" && issuesShown && (
                <span className="tag muted">
                  {issuesShown.all ? "all" : "mine"} {issuesShown.shown}/{issuesShown.total}
                </span>
              )}
              {tab === "issues" && list && source.kind !== "my-work" && (
                <button type="button" className="new-issue-button" onClick={() => setCreating(true)} disabled={creating}>
                  New issue
                </button>
              )}
              {tab !== "today" && current && (
                <button type="button" className="new-issue-button" onClick={() => setLinking(true)}>
                  Link repositories
                </button>
              )}
              {tab === "today" && todayShownList && (
                <span className="tag muted">
                  {todayShownList.all ? "all" : "mine"} {todayShownList.shown}/{todayShownList.total}
                </span>
              )}
            </header>
            <p className="muted">
              {tab === "today"
                ? `Across pinned projects${narrow && current ? ` · ${current.title} › ${narrow}` : ""}`
                : current
                  ? `${current.ref} · read as ${current.profile || "no profile"}`
                  : currentRepo
                    ? `Pinned repository · read as ${currentRepo.profile || "no profile"}`
                    : "Every profile's open items · always mine"}
            </p>
            <div
              role="tablist"
              aria-label="Tabs"
              className="tabs"
              onKeyDown={(e) => {
                // The tablist's keys (WAI-ARIA tabs, automatic activation): ←/→ move and select, Home/End jump.
                const order = tabs.map((t) => t.tab);
                const at = order.indexOf(tab);
                const next = { ArrowRight: at + 1, ArrowLeft: at + order.length - 1, Home: 0, End: order.length - 1 }[e.key];
                if (next === undefined) return;
                e.preventDefault();
                const t = order[next % order.length];
                setTab(t);
                e.currentTarget.querySelector<HTMLElement>(`#tab-${t}`)?.focus();
              }}
            >
              {tabs.map((t) => (
                <button
                  key={t.tab}
                  type="button"
                  role="tab"
                  id={`tab-${t.tab}`}
                  aria-selected={tab === t.tab}
                  tabIndex={tab === t.tab ? 0 : -1}
                  aria-controls={`panel-${t.tab}`}
                  onClick={() => setTab(t.tab)}
                >
                  {t.label}
                </button>
              ))}
            </div>
            {(searching || query) && (
              <input
                ref={searchField}
                type="search"
                className="search"
                aria-label="Search"
                placeholder="Search: number, title, Status, assignee"
                autoComplete="off"
                autoCorrect="off"
                autoCapitalize="off"
                spellCheck={false}
                autoFocus
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                onFocus={() => setSearching(true)}
                onBlur={() => setSearching(false)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    setSearching(false);
                    focusRow();
                  } else if (e.key === "Escape") {
                    e.preventDefault();
                    closeSearch();
                  }
                }}
              />
            )}
            {tab === "today" && (
              <section role="tabpanel" id="panel-today" aria-labelledby="tab-today" className="tabpanel">
                {today.state === "loading" && <p className="muted" aria-live="polite">Loading today's items…</p>}
                {today.state === "failed" && (
                  <div role="alert" className="problem">
                    <p>MoonLink could not load today's items: {today.error}</p>
                  </div>
                )}
                {todayShownList && (
                  <TodayList list={todayShownList} projects={projects} onShowAll={() => setAll(true)} searching={!!query.trim()} />
                )}
              </section>
            )}
            {tab === "prs" && (
              <section role="tabpanel" id="panel-prs" aria-labelledby="tab-prs" className="tabpanel">
                {pulls.state === "loading" && <p className="muted" aria-live="polite">Loading pull requests…</p>}
                {pulls.state === "failed" && (
                  <div role="alert" className="problem">
                    <p>MoonLink could not load the pull requests: {pulls.error}</p>
                  </div>
                )}
                {pulls.state === "loaded" && pullsShownList && (
                  <PullList
                    list={pullsShownList}
                    searching={!!query.trim()}
                    now={pulls.at}
                    onShowAll={() => setAll(true)}
                    selected={opened}
                    onSelect={openItem}
                  />
                )}
              </section>
            )}
            {tab === "issues" && (
              <section role="tabpanel" id="panel-issues" aria-labelledby="tab-issues" className="tabpanel">
                {issues.state === "loading" && <p className="muted" aria-live="polite">Loading issues…</p>}
                {issues.state === "failed" && (
                  <div role="alert" className="problem">
                    <p>MoonLink could not load the issues: {issues.error}</p>
                  </div>
                )}
                {issues.state === "loaded" && issuesShown && (
                  <IssueList
                    list={issuesShown}
                    searching={!!query.trim()}
                    now={issues.at}
                    collapsed={query.trim() ? none : (collapsed.get(currentKey) ?? none)}
                    onFold={foldIssue}
                    onShowAll={() => setAll(true)}
                    selected={opened}
                    onSelect={openItem}
                  />
                )}
              </section>
            )}
          </>
        )}
        {notice && (
          <p role={notice.error ? "alert" : "status"} aria-label="Last write" className={notice.error ? "status-line problem-line" : "status-line"}>
            {notice.text}
          </p>
        )}
      </main>
      <PaneResizer
        label="Resize the list"
        width={listPx}
        min={listWidth.min}
        max={listWidth.max}
        onResize={setListResize}
        onResized={(w) => remember({ ...ui, panes: { ...ui.panes, list: w } })}
      />
      <aside className="detail" aria-label="Detail" tabIndex={-1} ref={detailPane}>
        <div className="titlebar" />
        {source && source.kind !== "my-work" && creating && list ? (
          <NewIssueForm
            key={currentKey}
            title={current ? current.title || current.ref : source.ref}
            repositories={list.repositories ?? []}
            statuses={current ? (list.statusFields?.[current.ref]?.options ?? []) : undefined}
            repo={narrow}
            onCreate={(n) => create(source, n)}
            onCancel={() => setCreating(false)}
          />
        ) : source && opened ? (
          <div className="item-detail">
            <DetailHeader
              key={`header:${currentKey}:${opened}`}
              api={api}
              source={source}
              item={opened}
              version={`${refreshed}:${written}`}
            />
            <ItemActions
              key={`actions:${opened}`}
              row={openRow}
              statuses={openStatuses}
              onStatus={(status) => setStatus(openProject, opened, status)}
              onAssign={() => void write(() => api.Assign(source, opened))}
              copying={copying === opened}
              onCopying={(o) => setCopying(o ? opened : undefined)}
              copyTargets={() => api.CopyTargets(source, opened)}
              onCopy={(value) => void write(() => api.Copy(value))}
            />
            <Conversation key={`${opened}:${commented}`} api={api} source={source} item={opened} />
            <Composer
              key={opened}
              item={opened}
              onSubmit={async (body) => {
                const sent = await write(() => api.Comment(source, opened, body));
                if (sent) setCommented((c) => c + 1);
                return sent;
              }}
            />
          </div>
        ) : (
          <p className="muted placeholder">
            {tab === "prs" ? "Select a pull request to read its conversation." : "Select an issue to read its conversation."}
          </p>
        )}
      </aside>
      {linking && current && (
        <LinkPicker
          api={api}
          project={current.ref}
          title={current.title}
          onLink={(repo, link) => void write(() => api.Link(current.ref, repo, link))}
          onClose={() => setLinking(false)}
        />
      )}
      {palette && <CommandPalette commands={commands} onClose={() => setPalette(false)} />}
    </div>
  );
}