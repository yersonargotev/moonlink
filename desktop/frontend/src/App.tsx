import { useCallback, useEffect, useState } from "react";
import type { Api, Sidebar as SidebarData, UIState } from "./api";
import Onboarding from "./Onboarding";
import PaneResizer from "./PaneResizer";
import Sidebar from "./Sidebar";

type Load =
  | { state: "loading" }
  | { state: "failed"; error: string }
  | { state: "loaded"; sidebar: SidebarData };

/** The sidebar Pane's width in pixels: by default, and its limits. */
const sidebarWidth = { initial: 240, min: 180, max: 480 };

/**
 * The window: onboarding until MoonLink can work, then the Panes. It opens
 * where the user left it: the selected project, Tab, and Pane sizes are
 * remembered through the service (Application Support/MoonLink).
 */
export default function App({ api }: { api: Api }) {
  const [load, setLoad] = useState<Load>({ state: "loading" });
  const [ui, setUi] = useState<UIState>({ project: "", tab: "", panes: {} });
  const [width, setWidth] = useState<number>();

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

  const reload = useCallback(() => {
    setLoad({ state: "loading" });
    api.Sidebar().then(
      (sidebar) => setLoad({ state: "loaded", sidebar }),
      (err: unknown) => setLoad({ state: "failed", error: err instanceof Error ? err.message : String(err) }),
    );
  }, [api]);
  useEffect(reload, [reload]);

  if (load.state === "loaded" && load.sidebar.onboarding) {
    return <Onboarding onboarding={load.sidebar.onboarding} onCheckAgain={reload} />;
  }
  const projects = load.state === "loaded" ? (load.sidebar.projects ?? []) : [];
  const current = projects.find((p) => p.ref === ui.project) ?? projects[0];
  const sidebar = Math.min(sidebarWidth.max, Math.max(sidebarWidth.min, width ?? ui.panes?.sidebar ?? sidebarWidth.initial));

  return (
    <div className="window">
      <nav className="sidebar" aria-label="Sidebar" style={{ width: sidebar }}>
        <div className="titlebar" />
        {load.state === "loaded" && (
          <Sidebar projects={projects} selected={current?.ref} onSelect={(project) => remember({ ...ui, project })} />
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
      <main className="list">
        <div className="titlebar" />
        {load.state === "loading" && <p className="muted" aria-live="polite">Loading pinned projects…</p>}
        {load.state === "failed" && (
          <div role="alert" className="problem">
            <p>MoonLink could not load your pinned projects: {load.error}</p>
            <button type="button" onClick={reload}>Try again</button>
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
            <h1>{current.title}</h1>
            <p className="muted">{current.ref} · read as {current.profile || "no profile"}</p>
          </>
        )}
      </main>
    </div>
  );
}