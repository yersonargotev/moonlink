import { useEffect, useId, useRef, useState } from "react";

/** A command of the palette: a pinned project, an item, or an action. */
export interface Command {
  id: string;
  /** What it is: "Project", "Issue", "Pull request", or "Action". */
  group: string;
  label: string;
  /** Shown after the label, and matched too: a project's owner, an item's project, an action's key. */
  hint?: string;
  run(): void;
}

/** How many commands the palette lists at most; typing narrows the rest in. */
const limit = 50;

/**
 * The ⌘K command palette: a modal dialog with a combobox that narrows the
 * commands to those whose group, label, and hint hold every typed word.
 * ↓/↑ move, enter or a click runs the active one, and escape or a click
 * outside closes it, giving the focus back to where it was.
 */
export default function CommandPalette({ commands, onClose }: { commands: Command[]; onClose(): void }) {
  const [text, setText] = useState("");
  const [active, setActive] = useState(0);
  const list = useId();
  const back = useRef(document.activeElement as HTMLElement | null);
  useEffect(() => () => back.current?.focus(), []);

  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const shown = commands
    .filter((c) => {
      const s = `${c.group} ${c.label} ${c.hint ?? ""}`.toLowerCase();
      return words.every((w) => s.includes(w));
    })
    .slice(0, limit);
  const at = Math.min(active, shown.length - 1);
  const run = (c: Command | undefined) => {
    if (!c) return;
    onClose();
    c.run();
  };
  const optionId = (i: number) => `${list}-${i}`;

  return (
    <div className="palette-backdrop" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div role="dialog" aria-modal="true" aria-label="Command palette" className="palette">
        <input
          role="combobox"
          aria-label="Command"
          aria-expanded="true"
          aria-controls={list}
          aria-autocomplete="list"
          autoComplete="off"
          autoCorrect="off"
          autoCapitalize="off"
          spellCheck={false}
          aria-activedescendant={at >= 0 ? optionId(at) : undefined}
          placeholder="Go to a project or an item, or run an action"
          autoFocus
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setActive(0);
          }}
          onKeyDown={(e) => {
            if (e.key === "ArrowDown" || (e.ctrlKey && e.key === "n")) setActive(Math.min(at + 1, shown.length - 1));
            else if (e.key === "ArrowUp" || (e.ctrlKey && e.key === "p")) setActive(Math.max(at - 1, 0));
            else if (e.key === "Enter") run(shown[at]);
            else if (e.key === "Escape") onClose();
            else return;
            e.preventDefault();
            e.stopPropagation();
          }}
        />
        <ul role="listbox" id={list} aria-label="Commands" className="palette-list">
          {shown.map((c, i) => (
            <li
              key={c.id}
              id={optionId(i)}
              role="option"
              aria-label={[c.label, c.group, c.hint].filter(Boolean).join(", ")}
              aria-selected={i === at}
              className={i === at ? "palette-option active" : "palette-option"}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => run(c)}
            >
              <span className="palette-group">{c.group}</span>
              <span className="palette-label">{c.label}</span>
              {c.hint && <span className="palette-hint muted">{c.hint}</span>}
            </li>
          ))}
        </ul>
        {shown.length === 0 && <p className="muted palette-empty">No matching command</p>}
      </div>
    </div>
  );
}
