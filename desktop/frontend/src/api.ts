// The frontend's only door to Go: the Wails bindings generated from
// internal/desktop's Service (npm run bindings). Components take an Api so
// tests pass a typed fake instead.
import { Service } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";
import type { Sidebar } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

export type { Onboarding, PinnedProject, Sidebar } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

/** The Service methods the frontend calls. */
export interface Api {
  Sidebar(): Promise<Sidebar>;
}

/** The real bindings; tsc checks they still match Api. */
export const api: Api = Service;
