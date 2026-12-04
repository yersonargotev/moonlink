import { useRef, type KeyboardEvent, type PointerEvent } from "react";

interface Props {
  /** What the handle resizes, for screen readers ("Resize the sidebar"). */
  label: string;
  width: number;
  min: number;
  max: number;
  /** Called while the width changes. */
  onResize(width: number): void;
  /** Called with the final width, once a drag or a key press ends. */
  onResized(width: number): void;
}

const step = 16;

/**
 * The edge between two Panes: drag it, or focus it and use the arrow
 * keys (Home and End for the limits), to resize the Pane before it.
 */
export default function PaneResizer({ label, width, min, max, onResize, onResized }: Props) {
  const drag = useRef<{ x: number; width: number }>(null);
  const clamp = (w: number) => Math.min(max, Math.max(min, Math.round(w)));

  function onKeyDown(e: KeyboardEvent) {
    const next = { ArrowLeft: width - step, ArrowRight: width + step, Home: min, End: max }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    const w = clamp(next);
    onResize(w);
    onResized(w);
  }
  function onPointerDown(e: PointerEvent) {
    drag.current = { x: e.clientX, width };
    e.currentTarget.setPointerCapture?.(e.pointerId);
  }
  function onPointerMove(e: PointerEvent) {
    if (drag.current) onResize(clamp(drag.current.width + e.clientX - drag.current.x));
  }
  function onPointerUp(e: PointerEvent) {
    if (!drag.current) return;
    const w = clamp(drag.current.width + e.clientX - drag.current.x);
    drag.current = null;
    onResize(w);
    onResized(w);
  }

  return (
    <div
      role="separator"
      aria-label={label}
      aria-orientation="vertical"
      aria-valuenow={width}
      aria-valuemin={min}
      aria-valuemax={max}
      tabIndex={0}
      className="resizer"
      onKeyDown={onKeyDown}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
    />
  );
}
