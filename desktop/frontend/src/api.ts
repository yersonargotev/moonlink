// The frontend's only door to Go: the Wails bindings generated from
// internal/desktop's Service (npm run bindings). Components take an Api so
// tests pass a typed fake instead.
import { Service } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";
import type { IssueList, Sidebar, TodayList, UIState } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

export type {
  IssueList,
  IssueRow,
  Onboarding,
  PinnedProject,
  ProjectRepo,
  Sidebar,
  TodayGroup,
  TodayList,
  TodayRow,
  UIState,
} from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

/** The Service methods the frontend calls. */
export interface Api {
  Sidebar(): Promise<Sidebar>;
  /** The Issues tab of a pinned project, narrowed to repo unless "", in the scope (all, or only mine). */
  Issues(project: string, repo: string, all: boolean): Promise<IssueList>;
  /** The Today tab across pinned projects, the current project narrowed to repo unless "", in the scope. */
  Today(project: string, repo: string, all: boolean): Promise<TodayList>;
  /** What the app remembers between launches: project, Tab, Pane sizes. */
  UIState(): Promise<UIState>;
  SaveUIState(u: UIState): Promise<void>;
}

/** The real bindings; tsc checks they still match Api. */
export const api: Api = Service;
