import { useCallback, useEffect, useRef, useState } from "react";
import type { Api, Sidebar } from "./api";

/** The sidebar as last read: loading, failed before any read, or loaded. */
export type Load =
  | { state: "loading" }
  | { state: "failed"; error: string }
  | { state: "loaded"; sidebar: Sidebar };

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/**
 * The refresh: reading the sidebar, which refreshes every pinned board, at
 * once and then on ⌘R, the menu's View → Refresh, the window regaining
 * focus, and every refreshMinutes while the window is visible. onScope
 * gets the config's default scope from the first sidebar that has one.
 * refreshed counts the refreshes that landed, for the lists to read again.
 */
export function useRefresh(api: Api, onScope: (all: boolean) => void) {
  const [load, setLoad] = useState<Load>({ state: "loading" });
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
            onScope(sidebar.all);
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
  }, [api, onScope]);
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

  return { load, refreshing, refreshError, refreshed, refresh };
}
