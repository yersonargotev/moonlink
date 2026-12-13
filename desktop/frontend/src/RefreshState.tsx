import type { Problem, Sidebar } from "./api";

/**
 * The refresh state, as the TUI's status line shows it: Refreshing (with
 * a spinner) while a refresh runs, else when the last one landed.
 */
export default function RefreshState({ refreshing, updatedAt }: { refreshing: boolean; updatedAt: string }) {
  const at = updatedAt ? new Date(updatedAt) : undefined;
  return (
    <span role="status" className="refresh-state">
      {refreshing ? (
        <>
          <span className="spinner" aria-hidden="true" />
          Refreshing…
        </>
      ) : (
        at && `Updated ${at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false })}`
      )}
    </span>
  );
}

/**
 * Why the last refresh failed, with what to do and a retry: the refresh's
 * own error, or the first pinned project, pinned repository, or profile's
 * My work search that could not be read (with how many more), as the
 * TUI's "Refresh failed".
 */
export function RefreshProblem({ error, sidebar, onRetry }: { error?: string; sidebar: Sidebar; onRetry(): void }) {
  const failed: Problem[] = [
    ...(sidebar.projects ?? []).flatMap((p) => (p.problem ? [p.problem] : [])),
    ...(sidebar.repos ?? []).flatMap((r) => (r.problem ? [r.problem] : [])),
    ...(sidebar.myWorkProblems ?? []),
  ];
  const first = failed[0];
  if (!error && !first) return null;
  return (
    <div role="alert" className="problem refresh-problem">
      <p>
        {error ? `MoonLink could not refresh: ${error}` : first!.message}
        {!error && failed.length > 1 && ` (and ${failed.length - 1} more)`}
      </p>
      {!error && first!.command && <code>{first!.command}</code>}
      <button type="button" onClick={onRetry}>
        Try again
      </button>
    </div>
  );
}
