// The frontend's only door to Go: the Wails bindings generated from
// internal/desktop's Service (npm run bindings), and the Wails runtime's
// browser and the menu's refresh event. Components take an Api so tests
// pass a typed fake instead.
import { Browser, Events } from "@wailsio/runtime";
import { Service } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";
import type {
  Conversation,
  CopyTarget,
  Created,
  IssueList,
  ItemDetail,
  LinkRepo,
  NewIssue,
  PullList,
  Sidebar,
  Source,
  TodayList,
  UIState as BoundUIState,
} from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";
import { isTab, type Tab } from "./tabs";

/** What the app remembers between launches, its Tab typed as the frontend's Tab ("" before one was chosen). */
export type UIState = Omit<BoundUIState, "tab"> & { tab: Tab | "" };

export type {
  Conversation,
  CopyTarget,
  Created,
  IssueList,
  IssueRow,
  ItemDetail,
  Label,
  LinkRepo,
  Message,
  NewIssue,
  Onboarding,
  PinnedProject,
  PinnedRepository,
  Problem,
  ProjectRepo,
  PullList,
  PullRow,
  RelatedPull,
  ReviewThread,
  Sidebar,
  Source,
  StatusField,
  TodayGroup,
  TodayList,
  TodayRow,
} from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

/** The Service methods the frontend calls, and the default browser. */
export interface Api {
  Sidebar(): Promise<Sidebar>;
  /** The Issues tab of a Source (a pinned project narrowed to repo unless ""), in the scope (all, or only mine); My work is always mine. */
  Issues(source: Source, repo: string, all: boolean): Promise<IssueList>;
  /** The PRs tab of a Source (a pinned project's then its related pull requests, narrowed to repo unless ""), in the scope. */
  PullRequests(source: Source, repo: string, all: boolean): Promise<PullList>;
  /** The conversation of item ref of a Source, read from GitHub as the acting profile. */
  Conversation(source: Source, ref: string): Promise<Conversation>;
  /** The detail header of item ref of a Source: the TUI detail's facts, from the last refreshed snapshot. */
  Detail(source: Source, ref: string): Promise<ItemDetail>;
  /** Opens url in the default browser, outside the app. */
  OpenURL(url: string): Promise<void>;
  /** The Today tab across pinned projects and My work, pinned project project ("" for none) narrowed to repo unless "", in the scope. */
  Today(project: string, repo: string, all: boolean): Promise<TodayList>;
  /** What the app remembers between launches: the Source, Tab, Pane sizes. */
  UIState(): Promise<UIState>;
  SaveUIState(u: UIState): Promise<void>;
  /** Sets item ref's Status in pinned project project as the owning profile; resolves the outcome to report. */
  SetStatus(project: string, ref: string, status: string): Promise<string>;
  /** Assigns the acting profile's user to item ref of a Source; resolves the outcome to report. */
  Assign(source: Source, ref: string): Promise<string>;
  /** Comments on item ref of a Source as the acting profile's user; resolves the outcome to report. */
  Comment(source: Source, ref: string, body: string): Promise<string>;
  /** Creates an issue in a pinned project (with its Status) or a pinned repository, assigned to the creating profile's user. */
  CreateIssue(source: Source, n: NewIssue): Promise<Created>;
  /** The link picker of a pinned project: its linked repositories, then its owner's others. */
  Repositories(project: string): Promise<LinkRepo[] | null>;
  /** Links repo to the project as its owning profile, or unlinks it; resolves the outcome to report. */
  Link(project: string, repo: string, link: boolean): Promise<string>;
  /** The copy menu of item ref of a Source, as the TUI's y: its URL, reference, repo, project, and linked pull requests. */
  CopyTargets(source: Source, ref: string): Promise<CopyTarget[] | null>;
  /** Puts value on the clipboard; resolves the outcome to report. */
  Copy(value: string): Promise<string>;
  /** Calls listener on View → Refresh (⌘R) in the app's menu; returns the unsubscribe. */
  onRefresh(listener: () => void): () => void;
  /** Calls listener with the Tab of View → Issues, PRs, Today (⌘1–⌘3), if it names one; returns the unsubscribe. */
  onTab(listener: (tab: Tab) => void): () => void;
}

/** The real bindings, the browser, and the menu's refresh event; tsc checks they still match Api. */
export const api: Api = {
  ...Service,
  OpenURL: (url) => Browser.OpenURL(url),
  onRefresh: (listener) => Events.On("refresh", () => listener()),
  onTab: (listener) =>
    Events.On("tab", (e) => {
      const t = String(Array.isArray(e.data) ? e.data[0] : e.data);
      if (isTab(t)) listener(t);
    }),
};
