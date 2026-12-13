import type { PinnedProject, PinnedRepository, Source } from "./api";
import { myWork, projectSource, repoSource, sameSource, sourceKey } from "./sources";

/** What the lists show: a Source, a pinned project narrowed to one of its project repositories unless repo is "". */
export interface Selection {
  source: Source;
  repo: string;
}

interface Props {
  projects: PinnedProject[];
  repos: PinnedRepository[];
  selection?: Selection;
  onSelect(selection: Selection): void;
  /** Pinned project refs unfolded over their project repositories. */
  expanded: ReadonlySet<string>;
  onFold(project: string, expanded: boolean): void;
  /** The scope: the whole source, or only the profile user's items. */
  all: boolean;
  onScope(all: boolean): void;
  /** Whether the scope applies to what the list shows: not on My work's Issues and PRs, which are always mine. */
  scoped: boolean;
}

const sameRepo = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

/** byOwner groups items by their owner (case-insensitively), keeping the order Go sends them in. */
function byOwner<T extends { owner: string }>(items: T[]) {
  const owners: { owner: string; items: T[] }[] = [];
  for (const it of items) {
    const last = owners.at(-1);
    if (last && last.owner.toLowerCase() === it.owner.toLowerCase()) last.items.push(it);
    else owners.push({ owner: it.owner, items: [it] });
  }
  return owners;
}

/**
 * The sidebar Pane, as in the TUI: My work, then the Projects (the pinned
 * projects under their owners, each folding over its project
 * repositories, or how to pin one), then the Repositories (the pinned
 * repositories under their owners, named without them), and the scope.
 * Choosing My work, a project, or a repository selects it; choosing a
 * project also unfolds it; choosing a project repository narrows the
 * project's lists to it.
 */
export default function Sidebar({ projects, repos, selection, onSelect, expanded, onFold, all, onScope, scoped }: Props) {
  const current = selection?.source;
  // The one item of the tree in the Tab order: the selected entry.
  const focusable = !selection
    ? ""
    : selection.repo
      ? `${sourceKey(selection.source)} ${selection.repo.toLowerCase()}`
      : sourceKey(selection.source);
  /**
   * The tree's keys (WAI-ARIA tree view, and j/k/h/l as in the TUI): ↓/↑
   * move, Home/End jump, → unfolds a project or enters it, ← folds it or
   * goes out to its parent (the project, owner, or section), and enter or
   * space selects My work, a project, a project repository, or a pinned
   * repository. Owners and sections are tree items that always stay
   * unfolded (WebKit only exposes the tree as an outline to VoiceOver when
   * every level is made of tree items).
   */
  const keyDown = (e: React.KeyboardEvent<HTMLElement>) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    const items = Array.from(e.currentTarget.querySelectorAll<HTMLElement>("[role=treeitem]"));
    const at = items.findIndex((i) => i === document.activeElement);
    const item = items[at];
    if (!item) return;
    const { kind, ref, repo } = item.dataset;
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
        if (fold === "false" && kind === "project" && ref) onFold(ref, true);
        else if (fold === "true") go(at + 1);
        break;
      case "ArrowLeft":
      case "h":
        if (fold === "true" && kind === "project" && ref && !repo) onFold(ref, false);
        else item.parentElement?.closest<HTMLElement>("[role=treeitem]")?.focus();
        break;
      case "Enter":
      case " ":
        if (kind) onSelect({ source: { kind, ref: ref ?? "" }, repo: repo ?? "" });
        break;
      default:
        return;
    }
    e.preventDefault();
    e.stopPropagation();
  };
  const owners = byOwner(projects);
  const repoOwners = byOwner(repos);
  return (
    <>
      <ul role="tree" aria-label="My work, projects, and repositories" className="tree" onKeyDown={keyDown}>
        <li
          role="treeitem"
          aria-label="My work"
          aria-selected={sameSource(current, myWork)}
          tabIndex={focusable === sourceKey(myWork) ? 0 : -1}
          data-kind={myWork.kind}
          data-ref=""
          className="my-work"
          title="Every profile's open items"
          onClick={() => onSelect({ source: myWork, repo: "" })}
        >
          <div className={sameSource(current, myWork) ? "project-row current" : "project-row"}>
            <span className="fold" />
            <span className="project-title">My work</span>
          </div>
        </li>
        <li role="treeitem" aria-label="Projects" aria-expanded="true" aria-selected="false" tabIndex={-1} className="section">
          <span className="section-name" aria-hidden="true">
            Projects
          </span>
          <ul role="group">
            {projects.length === 0 && (
              <li role="none" className="pin-hint">
                <p className="muted">No pinned projects.</p>
                <p className="muted">Pin one with:</p>
                <code>moonlink project pin &lt;owner&gt;/&lt;number&gt;</code>
              </li>
            )}
            {owners.map((o) => (
              <li key={o.owner} role="treeitem" aria-label={o.owner} aria-expanded="true" aria-selected="false" tabIndex={-1} data-owner={o.owner} className="owner">
                <span className="owner-name" aria-hidden="true">{o.owner}</span>
                <ul role="group">
                  {o.items.map((p) => {
                    const source = projectSource(p.ref);
                    const repos = p.repos ?? [];
                    const folds = repos.length > 0;
                    const open = folds && expanded.has(p.ref);
                    const isCurrent = sameSource(current, source);
                    const name = p.title || p.ref;
                    return (
                      <li
                        key={p.ref}
                        role="treeitem"
                        aria-label={name}
                        aria-selected={isCurrent && !selection?.repo}
                        aria-expanded={folds ? open : undefined}
                        tabIndex={focusable === sourceKey(source) ? 0 : -1}
                        data-kind={source.kind}
                        data-ref={p.ref}
                        className="project"
                        title={p.error ? `${p.ref}: ${p.error}` : p.ref}
                        onClick={() => onSelect({ source, repo: "" })}
                      >
                        <div className={isCurrent ? "project-row current" : "project-row"}>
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
                                  aria-selected={isCurrent && !!selection?.repo && sameRepo(selection.repo, r.repo)}
                                  tabIndex={focusable === `${sourceKey(source)} ${r.repo.toLowerCase()}` ? 0 : -1}
                                  data-kind={source.kind}
                                  data-ref={p.ref}
                                  data-repo={r.repo}
                                  className="repo"
                                  title={r.repo}
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    onSelect({ source, repo: r.repo });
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
        </li>
        {repos.length > 0 && (
          <li role="treeitem" aria-label="Repositories" aria-expanded="true" aria-selected="false" tabIndex={-1} className="section">
            <span className="section-name" aria-hidden="true">
              Repositories
            </span>
            <ul role="group">
              {repoOwners.map((o) => (
                <li key={o.owner} role="treeitem" aria-label={o.owner} aria-expanded="true" aria-selected="false" tabIndex={-1} data-owner={o.owner} className="owner">
                  <span className="owner-name" aria-hidden="true">{o.owner}</span>
                  <ul role="group">
                    {o.items.map((r) => {
                      const source = repoSource(r.repo);
                      const isCurrent = sameSource(current, source);
                      return (
                        <li
                          key={r.repo}
                          role="treeitem"
                          aria-label={r.name}
                          aria-selected={isCurrent}
                          tabIndex={focusable === sourceKey(source) ? 0 : -1}
                          data-kind={source.kind}
                          data-ref={r.repo}
                          className="project pinned-repo"
                          title={r.error ? `${r.repo}: ${r.error}` : r.repo}
                          onClick={() => onSelect({ source, repo: "" })}
                        >
                          <div className={isCurrent ? "project-row current" : "project-row"}>
                            <span className="fold" />
                            <span className="project-title">{r.name}</span>
                            <span className="project-meta">{r.profile}</span>
                            {r.error && <span className="project-error">{r.error}</span>}
                          </div>
                        </li>
                      );
                    })}
                  </ul>
                </li>
              ))}
            </ul>
          </li>
        )}
      </ul>
      <div role="radiogroup" aria-label="Scope" aria-disabled={!scoped || undefined} className="scope" title={scoped ? undefined : "My work is always mine"}>
        {([["Mine", false], ["All", true]] as const).map(([label, value]) => (
          <label key={label}>
            <input type="radio" name="scope" checked={scoped ? all === value : !value} disabled={!scoped} onChange={() => onScope(value)} />
            {label}
          </label>
        ))}
      </div>
    </>
  );
}
