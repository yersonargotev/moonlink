import type { PinnedProject, TodayList as TodayListData } from "./api";
import { checksClass } from "./checks";

interface Props {
  list: TodayListData;
  /** The search is in use: an empty Today has nothing matching. */
  searching?: boolean;
  /** The pinned projects; those that failed to load show their error. */
  projects: PinnedProject[];
  /** Switch the scope to the whole projects. */
  onShowAll(): void;
}

/**
 * The Today tab's list: today's items across pinned projects in the groups
 * In progress, Up next, and Done, each row with its key, title, project,
 * checks cell (a pull request's; empty on an issue), and marker, as in the
 * TUI (internal/tui/today.go). The project column is
 * left out when every row shares it.
 */
export default function TodayList({ list, searching, projects, onShowAll }: Props) {
  const groups = list.groups ?? [];
  const rows = groups.flatMap((g) => g.rows ?? []);
  const severalProjects = rows.some((r) => r.project !== rows[0].project);
  const focusable = rows[0]?.ref; // the list's one Tab stop; j/k and the arrows move from it
  return (
    <>
      {projects
        .filter((p) => p.error)
        .map((p) => (
          <p key={p.ref} role="alert" className="problem-line">
            Error: {p.ref}: {p.error}
          </p>
        ))}
      {list.notice && <p className="muted">{list.notice}</p>}
      {rows.length === 0 &&
        (!list.all && !searching && list.total > 0 ? (
          <div className="empty">
            <p className="muted">
              {list.total === 1 ? "The only item is not yours." : `None of the ${list.total} items are yours.`}
            </p>
            <button type="button" onClick={onShowAll}>
              Show all
            </button>
          </div>
        ) : (
          <p className="muted">Nothing for today</p>
        ))}
      {groups.map((g) => {
        const id = `today-${g.id}`;
        const groupRows = g.rows ?? [];
        return (
          <section key={g.id} className="today-group">
            <h2 id={id}>
              {g.title} ({groupRows.length})
            </h2>
            <ul role="list" aria-labelledby={id} className="today-rows">
              {groupRows.map((r) => (
                <li
                  key={r.ref}
                  aria-label={`${r.ref} ${r.title}`}
                  data-row={r.ref}
                  tabIndex={r.ref === focusable && g === groups.find((x) => (x.rows ?? []).length > 0) ? 0 : -1}
                  className={severalProjects ? "today-row" : "today-row one-project"}
                >
                  <span className="key">{r.ref}</span>
                  <span className="title">
                    {r.parent && <span className="hint">↳ #{r.parent.split("#")[1]}</span>}
                    <span className="title-text">{r.title}</span>
                  </span>
                  {severalProjects && <span className="project-col">{r.project}</span>}
                  <span className={checksClass(r.checks)}>{r.checks}</span>
                  <span className={`marker status-${g.id.replace("_", "-")}`}>{r.marker}</span>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </>
  );
}
