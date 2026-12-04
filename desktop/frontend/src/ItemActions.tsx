import { useState } from "react";
interface Props {
  /** The open item's row in the list, when the list holds it. */
  row?: { status: string };
  /** The Status options the item can take, in order: none for a related pull request, which has no Status. */
  statuses: string[];
  onStatus(status: string): void;
  onAssign(): void;
}

/**
 * The open item's writes above its conversation, as the TUI's s and a
 * keys: its Status, picked from the project's options, and assigning the
 * owning profile's user.
 */
export default function ItemActions({ row, statuses, onStatus, onAssign }: Props) {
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
    </div>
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
