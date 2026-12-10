import { useEffect, useRef, useState } from "react";
import type { Api, IssueList, PullList, TodayList } from "./api";
import type { Selection } from "./Sidebar";
import type { Tab } from "./tabs";

/** A list as read: loading, failed, or loaded (at when it was read, for the ages). */
export type Read<L> = { state: "loading" } | { state: "failed"; error: string } | { state: "loaded"; list: L; at: Date };

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/**
 * The lists of the current project (currentRef), narrowed to narrow, in the
 * scope all: the Issues tab's, which the detail Pane and the new issue form
 * use on every Tab, and the PRs and Today tabs' while shown. Each is read
 * again when a refresh lands or a write is made (refreshed, written),
 * keeping what it shows until then; a narrowing the service dropped is
 * dropped from the selection too.
 */
export function useLists(api: Api, currentRef: string | undefined, narrow: string, all: boolean, tab: Tab,
  refreshed: number, written: number, setSelection: (s: Selection) => void) {
  const [issues, setIssues] = useState<Read<IssueList>>({ state: "loading" });
  const [pulls, setPulls] = useState<Read<PullList>>({ state: "loading" });
  const [today, setToday] = useState<Read<TodayList>>({ state: "loading" });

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
  }, [api, currentRef, narrow, all, refreshed, written]);

  const pullsShown = useRef(""); // the project, narrowing, and scope the PRs tab shows
  useEffect(() => {
    if (!currentRef || tab !== "prs") {
      pullsShown.current = "";
      return;
    }
    let stale = false;
    const key = [currentRef, narrow, all].join("\n");
    if (pullsShown.current !== key) setPulls({ state: "loading" }); // a refresh keeps the list until it lands
    pullsShown.current = key;
    api.PullRequests(currentRef, narrow, all).then(
      (list) => {
        if (stale) return;
        setPulls({ state: "loaded", list, at: new Date() });
        if (list.repo !== narrow) setSelection({ project: currentRef, repo: list.repo }); // the narrowing was dropped
      },
      (err: unknown) => !stale && setPulls({ state: "failed", error: message(err) }),
    );
    return () => {
      stale = true;
    };
  }, [api, currentRef, narrow, all, tab, refreshed, written]);

  // Today spans every pinned project; the narrowing applies to the current one.
  const todayShown = useRef(""); // the project, narrowing, and scope Today shows
  useEffect(() => {
    if (!currentRef || tab !== "today") {
      todayShown.current = "";
      return;
    }
    let stale = false;
    const key = [currentRef, narrow, all].join("\n");
    if (todayShown.current !== key) setToday({ state: "loading" }); // a refresh keeps Today until it lands
    todayShown.current = key;
    api.Today(currentRef, narrow, all).then(
      (list) => !stale && setToday({ state: "loaded", list, at: new Date() }),
      (err: unknown) => !stale && setToday({ state: "failed", error: message(err) }),
    );
    return () => {
      stale = true;
    };
  }, [api, currentRef, narrow, all, tab, refreshed, written]);

  return { issues, setIssues, pulls, setPulls, today };
}
