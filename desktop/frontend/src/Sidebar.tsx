import type { PinnedProject } from "./api";

/** What the lists show: a pinned project, narrowed to one of its project repositories unless repo is "". */
export interface Selection {
  project: string;
  repo: string;
}

interface Props {
  projects: PinnedProject[];
  selection?: Selection;
  onSelect(selection: Selection): void;
  /** Pinned project refs unfolded over their project repositories. */
  expanded: ReadonlySet<string>;
  onFold(project: string, expanded: boolean): void;
  /** The scope: the whole project, or only the profile user's items. */
  all: boolean;
  onScope(all: boolean): void;
}

const sameRepo = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

/**
 * The sidebar Pane: the pinned projects under their owners, in the order
 * Go sends them (grouped by owner), each folding over its project
 * repositories, and the scope, as in the TUI. Choosing a project selects
 * it whole and unfolds it; choosing a project repository narrows the lists
 * to it.
 */
export default function Sidebar({ projects, selection, onSelect, expanded, onFold, all, onScope }: Props) {
  const owners: { owner: string; projects: PinnedProject[] }[] = [];
  for (const p of projects) {
    const last = owners.at(-1);
    if (last && last.owner.toLowerCase() === p.owner.toLowerCase()) last.projects.push(p);
    else owners.push({ owner: p.owner, projects: [p] });
  }
  // The one item of the tree in the Tab order: the selected project or project repository.
  const focusable = selection?.repo ? `${selection.project} ${projects.find((p) => p.ref === selection.project)?.repos?.find((r) => sameRepo(r.repo, selection.repo))?.repo}` : selection?.project;
  /**
   * The tree's keys (WAI-ARIA tree view, and j/k/h/l as in the TUI): ↓/↑
   * move, Home/End jump, → unfolds a project or enters it, ← folds it or
   * goes out to the project or owner, and enter or space selects a
   * project or project repository. Owners are tree items that always
   * stay unfolded (WebKit only exposes the tree as an outline to VoiceOver
   * when every level is made of tree items).
   */
  const keyDown = (e: React.KeyboardEvent<HTMLElement>) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    const items = Array.from(e.currentTarget.querySelectorAll<HTMLElement>("[role=treeitem]"));
    const at = items.findIndex((i) => i === document.activeElement);
    const item = items[at];
    if (!item) return;
    const project = item.dataset.project;
    const repo = item.dataset.repo;
    const fold = item.getAttribute("aria-expanded");
    const go = (i: number) => items[Math.max(0, Math.min(i, items.length - 1))]?.focus();
    switch (e.key) {
      case "ArrowDown":
      case "j":
        go(at + 1);
        break;
      case "ArrowUp":
      case "k":
        go(at - 1);
        break;
      case "Home":
        go(0);
        break;
      case "End":
        go(items.length - 1);
        break;
      case "ArrowRight":
      case "l":
        if (fold === "false" && project) onFold(project, true);
        else if (fold === "true") go(at + 1);
        break;
      case "ArrowLeft":
      case "h":
        if (repo) items.find((i) => i.dataset.project === project && !i.dataset.repo)?.focus();
        else if (fold === "true" && project) onFold(project, false);
        else if (project) (item.parentElement?.closest<HTMLElement>("[data-owner]"))?.focus();
        break;
      case "Enter":
      case " ":
        if (project) onSelect({ project, repo: repo ?? "" });
        break;
      default:
        return;
    }
    e.preventDefault();
    e.stopPropagation();
  };
  return (
    <>
      <ul role="tree" aria-label="Pinned projects" className="tree" onKeyDown={keyDown}>
        {owners.map((o) => (
          <li key={o.owner} role="treeitem" aria-label={o.owner} aria-expanded="true" aria-selected="false" tabIndex={-1} data-owner={o.owner} className="owner">
            <span className="owner-name" aria-hidden="true">{o.owner}</span>
            <ul role="group">
              {o.projects.map((p) => {
                const repos = p.repos ?? [];
                const folds = repos.length > 0;
                const open = folds && expanded.has(p.ref);
                const current = p.ref === selection?.project;
                const name = p.title || p.ref;
                return (
                  <li
                    key={p.ref}
                    role="treeitem"
                    aria-label={name}
                    aria-selected={current && !selection?.repo}
                    aria-expanded={folds ? open : undefined}
                    tabIndex={focusable === p.ref ? 0 : -1}
                    data-project={p.ref}
                    className="project"
                    title={p.error ? `${p.ref}: ${p.error}` : p.ref}
                    onClick={() => onSelect({ project: p.ref, repo: "" })}
                  >
                    <div className={current ? "project-row current" : "project-row"}>
                      {folds ? (
                        <button
                          type="button"
                          className="fold"
                          tabIndex={-1}
                          aria-label={`${open ? "Collapse" : "Expand"} ${name}`}
                          onClick={(e) => {
                            e.stopPropagation();
                            onFold(p.ref, !open);
                          }}
                        >
                          {open ? "▾" : "▸"}
                        </button>
                      ) : (
                        <span className="fold" />
                      )}
                      <span className="project-title">{name}</span>
                      <span className="project-meta">{p.profile}</span>
                      {p.error && <span className="project-error">{p.error}</span>}
                    </div>
                    {open && (
                      <ul role="group">
                        {repos.map((r) => {
                          const [owner, rest] = r.repo.split("/");
                          const label = owner.toLowerCase() === p.owner.toLowerCase() ? rest : r.repo;
                          return (
                            <li
                              key={r.repo}
                              role="treeitem"
                              aria-label={`${label} ${r.items}`}
                              aria-selected={current && !!selection?.repo && sameRepo(selection.repo, r.repo)}
                              tabIndex={focusable === `${p.ref} ${r.repo}` ? 0 : -1}
                              data-project={p.ref}
                              data-repo={r.repo}
                              className="repo"
                              title={r.repo}
                              onClick={(e) => {
                                e.stopPropagation();
                                onSelect({ project: p.ref, repo: r.repo });
                              }}
                            >
                              <span className="repo-name">{label}</span>
                              <span className="repo-count">{r.items}</span>
                            </li>
                          );
                        })}
                      </ul>
                    )}
                  </li>
                );
              })}
            </ul>
          </li>
        ))}
      </ul>
      <div role="radiogroup" aria-label="Scope" className="scope">
        {([["Mine", false], ["All", true]] as const).map(([label, value]) => (
          <label key={label}>
            <input type="radio" name="scope" checked={all === value} onChange={() => onScope(value)} />
            {label}
          </label>
        ))}
      </div>
    </>
  );
}
