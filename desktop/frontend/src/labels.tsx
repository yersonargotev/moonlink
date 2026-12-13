import type { Label } from "./api";

/**
 * A Label pill's colors: its GitHub color as the background, and black
 * text on a light one or white text on a dark one, by its perceived
 * lightness with GitHub's own threshold, so a pill reads as on GitHub, the
 * same in the light and dark themes. Undefined when color is not 6-digit
 * hex, leaving the pill to the stylesheet.
 */
export function labelColors(color: string): { background: string; color: string } | undefined {
  if (!/^[0-9a-f]{6}$/i.test(color)) return undefined;
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(color.slice(i, i + 2), 16) / 255);
  const lightness = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  return { background: `#${color}`, color: lightness > 0.453 ? "#000000" : "#ffffff" };
}

/** A row's accessible name: "#<number> <title>", then its Labels' names when it has any. */
export function rowName(row: { number: number; title: string; labels: Label[] | null }) {
  const names = (row.labels ?? []).map((l) => l.name);
  return `#${row.number} ${row.title}` + (names.length ? `, labels: ${names.join(", ")}` : "");
}

/** A row's Labels as pills, after its title, with their names as the tooltip for the ones a narrow row clips. */
export function Labels({ labels }: { labels: Label[] | null }) {
  if (!labels?.length) return null;
  return (
    <span className="labels" title={labels.map((l) => l.name).join(", ")}>
      {labels.map((l) => (
        <LabelPill key={l.name} label={l} />
      ))}
    </span>
  );
}

/** A Label as a pill in its GitHub color (see labelColors). */
export function LabelPill({ label }: { label: Label }) {
  return (
    <span className="label" style={labelColors(label.color)}>
      {label.name}
    </span>
  );
}
