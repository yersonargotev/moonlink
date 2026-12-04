import { Tab as BoundTab } from "../bindings/github.com/yersonargotev/moonlink/internal/desktop";

/** A Tab (GLOSSARY.md): one of the values of the Go type desktop.Tab, which the View menu sends too. */
export type Tab = Exclude<`${BoundTab}`, "">;

/** The Tabs in order, as the tab list, ⌘1–⌘3, and the View menu have them, with their labels. */
export const tabs: readonly { tab: Tab; label: string }[] = [
  { tab: BoundTab.TabIssues, label: "Issues" },
  { tab: BoundTab.TabPRs, label: "PRs" },
  { tab: BoundTab.TabToday, label: "Today" },
];

/** isTab reports whether t names a Tab, as a remembered state or a menu event may not. */
export const isTab = (t: string): t is Tab => tabs.some((x) => x.tab === t);
