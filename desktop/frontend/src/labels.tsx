import { useLayoutEffect, type RefObject } from "react";
import type { Label } from "./api";

/**
 * A Label pill's colors: its GitHub color as the background, and black
 * text on a light one or white text on a dark one, by its perceived
 * lightness with GitHub's own threshold, so a pill reads as on GitHub, the
 * same in the light and dark themes. Undefined when color is not 6-digit
 * hex, leaving the pill to the stylesheet.
 */
export function labelColors(color: string): { background: string; color: string } | undefined {
  if (!isHex(color)) return undefined;
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(color.slice(i, i + 2), 16) / 255);
  const lightness = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  return { background: `#${color}`, color: lightness > 0.453 ? "#000000" : "#ffffff" };
}

const isHex = (color: string) => /^[0-9a-f]{6}$/i.test(color);

/** A row's accessible name: "#<number> <title>", then its Labels' names when it has any. */
export function rowName(row: { number: number; title: string; labels: Label[] | null }) {
  const names = (row.labels ?? []).map((l) => l.name);
  return `#${row.number} ${row.title}` + (names.length ? `, labels: ${names.join(", ")}` : "");
}

/**
 * A row's Labels column: each Label as a dot in its GitHub color (muted
 * when the color is not 6-digit hex) and its name, with every name as the
 * tooltip. The Labels that do not fit are hidden whole and counted in a
 * "+N" (see useLabelFit). Empty, and so taking no room, without Labels.
 */
export function LabelsCell({ labels }: { labels: Label[] | null }) {
  if (!labels?.length) return <span className="labels-col" />;
  return (
    <span className="labels-col" title={labels.map((l) => l.name).join(", ")}>
      <span className="labels-fit">
        {labels.map((l) => (
          <span key={l.name} className="lab">
            <i className="dot" style={isHex(l.color) ? { background: `#${l.color}` } : undefined} />
            <span className="name">{l.name}</span>
          </span>
        ))}
      </span>
      <span className="labels-more" hidden />
    </span>
  );
}

/**
 * Fits the Labels columns under list after each render and as it resizes:
 * a Label that wraps past the first line of its clipped box is hidden
 * whole, the "+N" after the box counts them, and the box shrinks to its
 * last shown Label so the "+N" follows it. The first Label always shows.
 */
export function useLabelFit(list: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const el = list.current;
    if (!el) return;
    fitLabels(el);
    if (typeof ResizeObserver === "undefined") return;
    let frame = 0;
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => fitLabels(el));
    });
    observer.observe(el);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame);
    };
  });
}

function fitLabels(root: HTMLElement) {
  const boxes = [...root.querySelectorAll<HTMLElement>(".labels-fit")];
  const more = (box: HTMLElement) => box.nextElementSibling as HTMLElement;
  const shown = (box: HTMLElement) => {
    const labs = [...box.children] as HTMLElement[];
    return labs.filter((l) => l.offsetTop === labs[0].offsetTop);
  };
  const count = (counts: number[]) =>
    boxes.forEach((box, i) => {
      more(box).hidden = counts[i] === 0;
      more(box).textContent = `+${counts[i]}`;
    });
  for (const box of boxes) {
    box.style.maxWidth = "";
    more(box).hidden = true;
  }
  count(boxes.map((box) => box.children.length - shown(box).length));
  // The "+N" takes room from its box: count again with it shown.
  const visible = boxes.map(shown);
  count(boxes.map((box, i) => box.children.length - visible[i].length));
  const widths = boxes.map((box, i) =>
    visible[i].length < box.children.length
      ? visible[i][visible[i].length - 1].getBoundingClientRect().right - box.getBoundingClientRect().left
      : 0,
  );
  boxes.forEach((box, i) => {
    if (widths[i] > 0) box.style.maxWidth = `${widths[i]}px`;
  });
}

/** A Label as a pill in its GitHub color (see labelColors), as the detail header shows it. */
export function LabelPill({ label }: { label: Label }) {
  return (
    <span className="label" style={labelColors(label.color)}>
      {label.name}
    </span>
  );
}

/**
 * A row's assignees as initials, at most three and then "+N", with their
 * logins as the tooltip and to screen readers. Empty without assignees.
 */
export function Assignees({ logins }: { logins: string[] | null }) {
  const all = logins ?? [];
  if (all.length === 0) return <span className="assignees" />;
  return (
    <span className="assignees" title={all.join(", ")}>
      <span aria-hidden="true" style={{ display: "contents" }}>
        {all.slice(0, 3).map((a) => (
          <span key={a} className="avatar">
            {initials(a)}
          </span>
        ))}
        {all.length > 3 && <span className="avatars-more">+{all.length - 3}</span>}
      </span>
      <span className="sr-only">{all.join(", ")}</span>
    </span>
  );
}

/** A login's first two letters, upper case: "alice" is "AL". */
const initials = (login: string) => (login.replace(/[^a-z0-9]/gi, "").slice(0, 2) || login.slice(0, 2)).toUpperCase();
