import { useCallback, useEffect, useRef, useState } from "react";
import type { Api, IssueList as IssueListData, Sidebar as SidebarData } from "./api";
import RefreshState, { RefreshProblem } from "./RefreshState";
import IssueList from "./IssueList";
import Onboarding from "./Onboarding";
import Sidebar, { type Selection } from "./Sidebar";

type Load =
  | { state: "loading" }
  | { state: "failed"; error: string }
  | { state: "loaded"; sidebar: SidebarData };

type Issues =
  | { state: "loading" }
  | { state: "failed"; error: string }
  | { state: "loaded"; list: IssueListData; at: Date };

const none: ReadonlySet<string> = new Set();

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/** toggled is set with key added or removed. */
function toggled(set: ReadonlySet<string>, key: string, add: boolean): Set<string> {
  const next = new Set(set);
  if (add) next.add(key);
  else next.delete(key);
  return next;
}

/** The window: onboarding until MoonLink can work, then the Panes. */
export default function App({ api }: { api: Api }) {
  const [load, setLoad] = useState<Load>({ state: "loading" });
  const [selection, setSelection] = useState<Selection>();
  const [all, setAll] = useState(false);
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  // Per pinned project, the issues collapsed over their sub-issues, for the session.
  const [collapsed, setCollapsed] = useState<ReadonlyMap<string, ReadonlySet<string>>>(new Map());
  const [issues, setIssues] = useState<Issues>({ state: "loading" });
  const [refreshing, setRefreshing] = useState(false);
  const [refreshError, setRefreshError] = useState<string>();
  // Bumped by every refresh that lands, so the list reads the new board.
  const [refreshed, setRefreshed] = useState(0);
  const inFlight = useRef(false);
  const scoped = useRef(false); // the scope came from the config once; the user's choice holds after

  // refresh reloads the sidebar, which refreshes every pinned board, and
  // then the list, keeping what is shown meanwhile. A request while one
  // runs is dropped: the running one is as fresh.
  const refresh = useCallback(() => {
    if (inFlight.current) return;
    inFlight.current = true;
    setRefreshing(true);
    api
      .Sidebar()
      .then(
        (sidebar) => {
          setLoad({ state: "loaded", sidebar });
          setRefreshError(undefined);
          if (!scoped.current && !sidebar.onboarding) {
            scoped.current = true;
            setAll(sidebar.all);
          }
          setRefreshed((n) => n + 1);
        },
        (err: unknown) => {
          setLoad((l) => (l.state === "loaded" ? l : { state: "failed", error: message(err) }));
          setRefreshError(message(err));
        },
      )
      .finally(() => {
        inFlight.current = false;
        setRefreshing(false);
      });
  }, [api]);
  useEffect(refresh, [refresh]);

  // ⌘R and the menu's View → Refresh, the window regaining focus, and every
  // refreshMinutes while the window is visible.
  const minutes = (load.state === "loaded" && load.sidebar.refreshMinutes) || 5;
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "r") {
        e.preventDefault();
        refresh();
      }
    };
    window.addEventListener("keydown", onKey);
    window.addEventListener("focus", refresh);
    const off = api.onRefresh(refresh);
    const timer = setInterval(() => document.visibilityState === "visible" && refresh(), minutes * 60_000);
    return () => {
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("focus", refresh);
      off();
      clearInterval(timer);
    };
  }, [api, refresh, minutes]);

  const projects = load.state === "loaded" ? (load.sidebar.projects ?? []) : [];
  const current = projects.find((p) => p.ref === selection?.project) ?? projects[0];
  const narrow = current && selection?.project === current.ref ? selection.repo : "";

  // The current project starts unfolded over its project repositories.
  const currentRef = current?.ref;
  useEffect(() => {
    if (currentRef) setExpanded((e) => (e.has(currentRef) ? e : toggled(e, currentRef, true)));
  }, [currentRef]);

  const listed = useRef(""); // the project, narrowing, and scope the list shows
  useEffect(() => {
    if (!currentRef) return;
    let stale = false;
    const key = [currentRef, narrow, all].join("\n");
    if (listed.current !== key) setIssues({ state: "loading" }); // a refresh keeps the list until it lands
    listed.current = key;
    api.Issues(currentRef, narrow, all).then(
      (list) => {
        if (stale) return;
        setIssues({ state: "loaded", list, at: new Date() });
        if (list.repo !== narrow) setSelection({ project: currentRef, repo: list.repo }); // the narrowing was dropped
      },
      (err: unknown) => !stale && setIssues({ state: "failed", error: message(err) }),
    );
    return () => {
      stale = true;
    };
  }, [api, currentRef, narrow, all, refreshed]);

  if (load.state === "loaded" && load.sidebar.onboarding) {
    return <Onboarding onboarding={load.sidebar.onboarding} onCheckAgain={refresh} />;
  }

  const select = (s: Selection) => {
    setSelection(s);
    if (!s.repo) setExpanded((e) => toggled(e, s.project, true));
  };

  return (
    <div className="window">
      <nav className="sidebar" aria-label="Sidebar">
        <div className="titlebar" />
        {load.state === "loaded" && (
          <Sidebar
            projects={projects}
            selection={current && { project: current.ref, repo: narrow }}
            onSelect={select}
            expanded={expanded}
            onFold={(ref, open) => setExpanded((e) => toggled(e, ref, open))}
            all={all}
            onScope={setAll}
          />
        )}
      </nav>
      <main className="list">
        <div className="titlebar">
          <RefreshState refreshing={refreshing} updatedAt={load.state === "loaded" ? (load.sidebar.updatedAt ?? "") : ""} />
        </div>
        {load.state === "loaded" && <RefreshProblem error={refreshError} projects={projects} onRetry={refresh} />}
        {load.state === "loading" && <p className="muted" aria-live="polite">Loading pinned projects…</p>}
        {load.state === "failed" && (
          <div role="alert" className="problem">
            <p>MoonLink could not load your pinned projects: {load.error}</p>
            <button type="button" onClick={refresh}>Try again</button>
          </div>
        )}
        {load.state === "loaded" && !current && (
          <div className="empty">
            <p>No pinned projects.</p>
            <p className="muted">Pin one with:</p>
            <code>moonlink project pin &lt;owner&gt;/&lt;number&gt;</code>
          </div>
        )}
        {current && (
          <>
            <header className="list-head">
              <h1>
                {current.title}
                {narrow && <span className="narrowing"> › {narrow}</span>}
              </h1>
              {issues.state === "loaded" && (
                <span className="tag muted">
                  {issues.list.all ? "all" : "mine"} {issues.list.shown}/{issues.list.total}
                </span>
              )}
            </header>
            <p className="muted">{current.ref} · read as {current.profile || "no profile"}</p>
            <div role="tablist" aria-label="Tabs" className="tabs">
              <button type="button" role="tab" id="tab-issues" aria-selected="true" aria-controls="panel-issues">
                Issues
              </button>
            </div>
            <section role="tabpanel" id="panel-issues" aria-labelledby="tab-issues" className="tabpanel">
              {issues.state === "loading" && <p className="muted" aria-live="polite">Loading issues…</p>}
              {issues.state === "failed" && (
                <div role="alert" className="problem">
                  <p>MoonLink could not load the issues: {issues.error}</p>
                </div>
              )}
              {issues.state === "loaded" && (
                <IssueList
                  list={issues.list}
                  now={issues.at}
                  collapsed={collapsed.get(current.ref) ?? none}
                  onFold={(ref, fold) =>
                    setCollapsed((c) => new Map(c).set(current.ref, toggled(c.get(current.ref) ?? none, ref, fold)))
                  }
                  onShowAll={() => setAll(true)}
                />
              )}
            </section>
          </>
        )}
      </main>
    </div>
  );
}
