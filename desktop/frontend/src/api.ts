// The frontend's only door to Go: the Wails bindings generated from
// internal/desktop's Service (npm run bindings). Components take an Api so
// tests pass a typed fake instead.
import { Events } from "@wailsio/runtime";
import { Service } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";
import type { IssueList, Sidebar } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

export type {
  IssueList,
  IssueRow,
  Onboarding,
  PinnedProject,
  Problem,
  ProjectRepo,
  Sidebar,
} from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

/** The Service methods the frontend calls. */
export interface Api {
  Sidebar(): Promise<Sidebar>;
  /** The Issues tab of a pinned project, narrowed to repo unless "", in the scope (all, or only mine). */
  Issues(project: string, repo: string, all: boolean): Promise<IssueList>;
  /** Calls listener on View → Refresh (⌘R) in the app's menu; returns the unsubscribe. */
  onRefresh(listener: () => void): () => void;
}

/** The real bindings, and the menu's refresh event; tsc checks they still match Api. */
export const api: Api = { ...Service, onRefresh: (listener) => Events.On("refresh", () => listener()) };
