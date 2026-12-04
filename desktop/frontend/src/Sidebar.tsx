import type { PinnedProject } from "./api";

interface Props {
  projects: PinnedProject[];
  selected?: string;
  onSelect(ref: string): void;
}

/**
 * The sidebar Pane: the pinned projects under their owners, in the order
 * Go sends them (grouped by owner), as in the TUI.
 */
export default function Sidebar({ projects, selected, onSelect }: Props) {
  const owners: { owner: string; projects: PinnedProject[] }[] = [];
  for (const p of projects) {
    const last = owners.at(-1);
    if (last && last.owner.toLowerCase() === p.owner.toLowerCase()) last.projects.push(p);
    else owners.push({ owner: p.owner, projects: [p] });
  }
  return (
    <ul role="tree" aria-label="Pinned projects" className="tree">
      {owners.map((o) => (
        <li key={o.owner} role="treeitem" aria-label={o.owner} aria-expanded="true" aria-selected="false" className="owner">
          <span className="owner-name" aria-hidden="true">{o.owner}</span>
          <ul role="group">
            {o.projects.map((p) => (
              <li
                key={p.ref}
                role="treeitem"
                aria-selected={p.ref === selected}
                className="project"
                title={p.error ? `${p.ref}: ${p.error}` : p.ref}
                onClick={() => onSelect(p.ref)}
              >
                <span className="project-title">{p.title || p.ref}</span>
                <span className="project-meta">{p.profile}</span>
                {p.error && <span className="project-error">{p.error}</span>}
              </li>
            ))}
          </ul>
        </li>
      ))}
    </ul>
  );
}
