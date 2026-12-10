import { useEffect, useRef, useState } from "react";
import type { CopyTarget } from "./api";

interface Props {
  /** The open item's row in the list, when the list holds it. */
  row?: { status: string };
  /** The Status options the item can take, in order: none for a related pull request, which has no Status. */
  statuses: string[];
  onStatus(status: string): void;
  onAssign(): void;
  /** Whether the copy menu is open; the list's y and the command palette open it too. */
  copying: boolean;
  onCopying(open: boolean): void;
  /** Reads the copy menu's values, as the TUI's y offers them. */
  copyTargets(): Promise<CopyTarget[] | null>;
  onCopy(value: string): void;
}

/**
 * The open item's actions above its conversation, as the TUI's s, a, and y
 * keys: its Status, picked from the project's options, assigning the
 * owning profile's user, and the copy menu.
 */
export default function ItemActions({ row, statuses, onStatus, onAssign, copying, onCopying, copyTargets, onCopy }: Props) {
  return (
    <div role="toolbar" aria-label="Item actions" className="item-actions">
      {row && statuses.length > 0 && (
        <select
          aria-label="Status"
          value={row.status}
          onChange={(e) => {
            if (e.target.value && e.target.value !== row.status) onStatus(e.target.value);
          }}
        >
          {!statuses.includes(row.status) && (
            <option value={row.status} disabled>
              {row.status || "No Status"}
            </option>
          )}
          {statuses.map((s) => (
            <option key={s} value={s}>
              {s}
            </option>
          ))}
        </select>
      )}
      <button type="button" onClick={onAssign}>
        Assign me
      </button>
      <span className="copy">
        <button type="button" aria-haspopup="menu" aria-expanded={copying} onClick={() => onCopying(!copying)}>
          Copy
        </button>
        {copying && <CopyMenu targets={copyTargets} onCopy={onCopy} onClose={() => onCopying(false)} />}
      </span>
    </div>
  );
}

/**
 * The copy menu (WAI-ARIA menu): one item per value, focused when it
 * opens; ↓/↑ move, enter or a click copies, escape closes.
 */
function CopyMenu({ targets, onCopy, onClose }: { targets(): Promise<CopyTarget[] | null>; onCopy(value: string): void; onClose(): void }) {
  const [shown, setShown] = useState<CopyTarget[]>();
  const menu = useRef<HTMLUListElement>(null);
  const read = useRef(targets);
  useEffect(() => {
    read.current().then((t) => setShown(t ?? []), () => setShown([]));
  }, []);
  useEffect(() => {
    if (shown) menu.current?.querySelector<HTMLElement>("[role=menuitem]")?.focus();
  }, [shown]);
  const copy = (value: string) => {
    onClose();
    onCopy(value);
  };
  return (
    <ul
      role="menu"
      aria-label="Copy"
      className="copy-menu"
      ref={menu}
      onKeyDown={(e) => {
        const items = Array.from(menu.current?.querySelectorAll<HTMLElement>("[role=menuitem]") ?? []);
        const at = items.indexOf(document.activeElement as HTMLElement);
        if (e.key === "ArrowDown") items[Math.min(at + 1, items.length - 1)]?.focus();
        else if (e.key === "ArrowUp") items[Math.max(at - 1, 0)]?.focus();
        else if (e.key === "Escape") {
          onClose();
          (menu.current?.parentElement?.querySelector("button") as HTMLElement | null)?.focus();
        } else return;
        e.preventDefault();
      }}
    >
      {!shown && <li className="muted">Loading…</li>}
      {shown?.map((t) => (
        <li key={t.label} role="none">
          <button type="button" role="menuitem" tabIndex={-1} onClick={() => copy(t.value)}>
            <span className="copy-label">{t.label}</span> <span className="muted">{t.value}</span>
          </button>
        </li>
      ))}
    </ul>
  );
}

/**
 * The comment composer under the open item's conversation, as the TUI's c
 * key. A failed comment keeps its text, so it can be sent again.
 */
export function Composer({ item, onSubmit }: { item: string; onSubmit(body: string): Promise<boolean> }) {
  const [body, setBody] = useState("");
  const [sending, setSending] = useState(false);
  const send = async () => {
    setSending(true);
    const sent = await onSubmit(body);
    setSending(false);
    if (sent) setBody("");
  };
  return (
    <form
      className="composer"
      aria-label={`Comment on ${item}`}
      onSubmit={(e) => {
        e.preventDefault();
        void send();
      }}
    >
      <textarea
        aria-label="Comment"
        placeholder="Write a comment…"
        value={body}
        disabled={sending}
        onChange={(e) => setBody(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
            e.preventDefault();
            void send();
          }
        }}
      />
      <button type="submit" disabled={sending || !body.trim()}>
        {sending ? "Commenting…" : "Comment"}
      </button>
    </form>
  );
}
