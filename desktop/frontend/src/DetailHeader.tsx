import { useEffect, useState, type ReactNode } from "react";
import type { Api, ItemDetail, Source } from "./api";
import { checksClass } from "./checks";
import { LabelPill } from "./labels";

type Load = { state: "loading" } | { state: "failed"; error: string } | { state: "loaded"; detail: ItemDetail };

interface Props {
  api: Api;
  /** The Source the item was selected in. */
  source: Source;
  /** The item's "<owner>/<repo>#<number>". */
  item: string;
  /** Changes when a refresh or a write lands, so the header reads the item again. */
  version: string;
}

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));

/**
 * The detail Pane's header: the facts the TUI's detail shows, as the
 * service reads them from the snapshot. The title, then a summary line
 * (item reference, state, review, Status or "not in project", comments)
 * colored as the list cells, then the fields, "—" when empty; an open
 * pull request's Checks and Conflict follow its Labels, as in the TUI. Each value
 * is a group named by its field for screen readers. It reads the item again after
 * every refresh and write, keeping what it shows meanwhile.
 */
export default function DetailHeader({ api, source, item, version }: Props) {
  const [load, setLoad] = useState<Load>({ state: "loading" });
  useEffect(() => {
    let stale = false;
    api.Detail(source, item).then(
      (detail) => !stale && setLoad({ state: "loaded", detail }),
      (err: unknown) => !stale && setLoad((l) => (l.state === "loaded" ? l : { state: "failed", error: message(err) })),
    );
    return () => {
      stale = true;
    };
  }, [api, source.kind, source.ref, item, version]); // source by value: a new object each render names the same Source

  if (load.state !== "loaded") {
    return (
      <header className="detail-header">
        <p className="muted">
          {item}
          {load.state === "failed" && ` · MoonLink could not read its details: ${load.error}`}
        </p>
      </header>
    );
  }
  const d = load.detail;
  const list = (values: string[] | null) => (values ?? []).join(", ");
  const status = !d.inProject ? (
    <Field name="Status" hidden className="muted">not in project</Field>
  ) : d.status ? (
    <Field name="Status" hidden className={d.statusGroup ? `status status-${d.statusGroup.replace("_", "-")}` : "status"}>
      {d.status}
    </Field>
  ) : (
    <Field name="Status" hidden className="muted">No status</Field>
  );
  const labels = d.labels ?? [];
  return (
    <header className="detail-header" role="group" aria-label="Item details">
      <h2>{d.title}</h2>
      <div className="fields">
        <div className="summary">
          <Field name="Reference" hidden>
            <a href={d.url}>{d.ref}</a>
          </Field>
          <Field name="State" hidden className={`pr-state ${d.state}`}>{d.state}</Field>
          {d.review && <Field name="Review" hidden className={`review review-${d.review}`}>{d.review}</Field>}
          {status}
          <Field name="Comments" hidden>{d.comments === 1 ? "1 comment" : `${d.comments} comments`}</Field>
        </div>
        <Field name="Project">{`${d.project} ${d.projectTitle}`.trim()}</Field>
        {d.profile && <Field name="Profile">{d.profile}</Field>}
        <Field name="Repo">{d.repo}</Field>
        {d.parent && <Field name="Parent">{`${d.parent} ${d.parentTitle}`.trim()}</Field>}
        {d.subIssues && <Field name="Sub-issues">{`${d.subIssues.completed}/${d.subIssues.total}`}</Field>}
        <Field name="Assignees">{list(d.assignees)}</Field>
        <Field name="Labels">
          {labels.length > 0 && labels.map((l) => <LabelPill key={l.name} label={l} />)}
        </Field>
        {d.checks && (
          <>
            <Field name="Checks" className={checksClass(d.checks.checks)}>
              {d.checks.checks}
            </Field>
            <Field name="Conflict" className={checksClass(d.checks.conflict ? "conflict" : "")}>
              {d.checks.conflict ? "yes" : "no"}
            </Field>
          </>
        )}
        <Field name="Branch">{list(d.branches)}</Field>
        {d.kind === "pull_request" ? <Field name="Author">{d.author}</Field> : <Field name="PRs">{list(d.pullRequests)}</Field>}
      </div>
    </header>
  );
}

/**
 * A field: its name, then its value, "—" when empty. The value is a group
 * named after the field, so a screen reader says which field it reads;
 * the shown name is left out of the accessibility tree, as the group
 * already says it. hidden leaves the name off the screen too, for the
 * summary line, where the value says what it is, as in the TUI.
 */
function Field({ name, hidden = false, className, children }: {
  name: string; hidden?: boolean; className?: string; children: ReactNode;
}) {
  const empty = children === "" || children === false || children === null || children === undefined;
  return (
    <div className={hidden ? "summary-field" : "field"}>
      {!hidden && (
        <span className="field-name muted" aria-hidden="true">
          {name}
        </span>
      )}
      <span role="group" aria-label={name} className={className ? `value ${className}` : "value"}>
        {empty ? "—" : children}
      </span>
    </div>
  );
}
