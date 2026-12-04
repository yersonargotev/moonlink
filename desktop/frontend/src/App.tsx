import { useCallback, useEffect, useState } from "react";
import type { Api, Sidebar as SidebarData } from "./api";
import Onboarding from "./Onboarding";
import Sidebar from "./Sidebar";

type Load =
  | { state: "loading" }
  | { state: "failed"; error: string }
  | { state: "loaded"; sidebar: SidebarData };

/** The window: onboarding until MoonLink can work, then the Panes. */
export default function App({ api }: { api: Api }) {
  const [load, setLoad] = useState<Load>({ state: "loading" });
  const [selected, setSelected] = useState<string>();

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
  const current = projects.find((p) => p.ref === selected) ?? projects[0];

  return (
    <div className="window">
      <nav className="sidebar" aria-label="Sidebar">
        <div className="titlebar" />
        {load.state === "loaded" && <Sidebar projects={projects} selected={current?.ref} onSelect={setSelected} />}
      </nav>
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
