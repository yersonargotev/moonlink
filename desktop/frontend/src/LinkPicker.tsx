import { useEffect, useId, useRef, useState } from "react";
import type { Api, LinkRepo } from "./api";

interface Props {
  api: Api;
  /** The pinned project's ref ("<owner>/<number>") and title. */
  project: string;
  title: string;
  /** Links repo to the project, or unlinks it; the picker has closed by then. */
  onLink(repo: string, link: boolean): void;
  onClose(): void;
}

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/**
 * The link picker, as the TUI's L: a modal dialog listing the repositories
 * linked to the project, then the rest of its owner's, filtered by what is
 * typed. ↓/↑ move; enter or a click links the active repository, or asks
 * to unlink it when it is linked. Escape closes it.
 */
export default function LinkPicker({ api, project, title, onLink, onClose }: Props) {
  const [repos, setRepos] = useState<LinkRepo[]>();
  const [error, setError] = useState<string>();
  const [text, setText] = useState("");
  const [active, setActive] = useState(0);
  const [confirm, setConfirm] = useState<string>();
  const list = useId();
  const back = useRef(document.activeElement as HTMLElement | null);
  const field = useRef<HTMLInputElement>(null);
  // Focused once mounted, after the command palette that may have opened it gives the focus back.
  useEffect(() => {
    field.current?.focus();
    return () => back.current?.focus();
  }, []);
  useEffect(() => {
    api.Repositories(project).then(
      (r) => setRepos(r ?? []),
      (err: unknown) => setError(message(err)),
    );
  }, [api, project]);

  const shown = (repos ?? []).filter((r) => r.repo.toLowerCase().includes(text.trim().toLowerCase()));
  const at = Math.min(active, shown.length - 1);
  const pick = (r: LinkRepo | undefined) => {
    if (!r) return;
    if (r.linked) {
      setConfirm(r.repo);
      return;
    }
    onClose();
    onLink(r.repo, true);
  };
  const optionId = (i: number) => `${list}-${i}`;

  return (
    <div className="palette-backdrop" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label={`Link repositories · ${title || project}`}
        className="palette"
        onKeyDown={(e) => {
          if (e.key !== "Escape") return;
          e.preventDefault();
          e.stopPropagation();
          if (confirm) setConfirm(undefined);
          else onClose();
        }}
      >
        {confirm ? (
          <div className="link-confirm">
            <p>
              Unlink {confirm} from {project}?
            </p>
            <button
              type="button"
              autoFocus
              onClick={() => {
                onClose();
                onLink(confirm, false);
              }}
            >
              Unlink
            </button>
            <button type="button" onClick={() => setConfirm(undefined)}>
              Keep
            </button>
          </div>
        ) : (
          <>
            <input
              role="combobox"
              aria-label="Filter repositories"
              aria-expanded="true"
              aria-controls={list}
              aria-autocomplete="list"
              autoComplete="off"
              autoCorrect="off"
              autoCapitalize="off"
              spellCheck={false}
              aria-activedescendant={at >= 0 ? optionId(at) : undefined}
              placeholder="Filter repositories"
              ref={field}
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                setActive(0);
              }}
              onKeyDown={(e) => {
                if (e.key === "ArrowDown" || (e.ctrlKey && e.key === "n")) setActive(Math.min(at + 1, shown.length - 1));
                else if (e.key === "ArrowUp" || (e.ctrlKey && e.key === "p")) setActive(Math.max(at - 1, 0));
                else if (e.key === "Enter") pick(shown[at]);
                else return;
                e.preventDefault();
                e.stopPropagation();
              }}
            />
            {!repos && !error && <p className="muted palette-empty">Loading repositories…</p>}
            {error && (
              <p role="alert" className="problem-line palette-empty">
                {error}
              </p>
            )}
            <ul role="listbox" id={list} aria-label="Repositories" className="palette-list">
              {shown.map((r, i) => (
                <li
                  key={r.repo}
                  id={optionId(i)}
                  role="option"
                  aria-label={r.linked ? `${r.repo}, linked` : r.repo}
                  aria-selected={i === at}
                  className={i === at ? "palette-option active" : "palette-option"}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => pick(r)}
                >
                  <span className="palette-label">{r.repo}</span>
                  {r.linked && <span className="palette-hint muted">linked</span>}
                </li>
              ))}
            </ul>
            {repos && shown.length === 0 && <p className="muted palette-empty">No matching repositories</p>}
          </>
        )}
      </div>
    </div>
  );
}
