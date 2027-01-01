import { type RefObject, useLayoutEffect, useRef } from "react";

/** A row that moved between two renders: its id and how far it moved, its old top less its new one. */
export type Move = { id: string; dy: number };

/** The rows that are in both layouts (each a row's id to its top) and sit somewhere else in the second. */
export function moves(
  before: ReadonlyMap<string, number>,
  after: ReadonlyMap<string, number>,
): Move[] {
  const out: Move[] = [];
  for (const [id, top] of after) {
    const was = before.get(id);
    if (was !== undefined && was !== top) out.push({ id, dy: was - top });
  }
  return out;
}

/** A motion token's length in milliseconds, from its CSS value ("240ms", "1.2s"); 0 when it is missing. */
export function milliseconds(value: string): number {
  const v = value.trim();
  const n = Number.parseFloat(v);
  if (Number.isNaN(n)) return 0;
  return v.endsWith("ms") ? n : n * 1000;
}

/**
 * After a render where the list's rows (the children of list, one per id) changed order, each row that moved is put
 * back where it was and slides to its new place (FLIP). lifted, the row the user moved, rises over the others as it
 * goes. The lengths are the motion tokens, 0 under reduced motion, when nothing moves. A row's top is measured from
 * the list's, so a scroll or an ancestor's motion (a sheet rising as it opens) between two renders is not a move. A
 * row not laid out yet (in a sheet that opens in the same render) has no top; the rows are measured again on the
 * next frame. A slide still running when the order changes again is cancelled first, so each row is measured where
 * it is laid out.
 */
export function useSlide(
  list: RefObject<HTMLElement | null>,
  ids: string[],
  lifted?: string,
) {
  const tops = useRef(new Map<string, number>());
  const running = useRef(new Set<Animation>());
  const order = ids.join("\n");
  // biome-ignore lint/correctness/useExhaustiveDependencies: measures only when the order changes
  useLayoutEffect(() => {
    for (const animation of running.current) animation.cancel();
    running.current.clear();
    const parent = list.current;
    if (!parent) return;
    const rows = parent.children;
    const byId = new Map<string, HTMLElement>();
    ids.forEach((id, i) => {
      const row = rows[i] as HTMLElement | undefined;
      if (row) byId.set(id, row);
    });
    const measure = () => {
      const now = new Map<string, number>();
      const top = parent.getBoundingClientRect().top;
      for (const [id, row] of byId) {
        if (row.offsetParent)
          now.set(id, row.getBoundingClientRect().top - top);
      }
      return now;
    };
    const now = measure();
    for (const { id, dy } of moves(tops.current, now)) {
      const row = byId.get(id);
      if (!row) continue;
      const animation = slide(row, dy, id === lifted);
      if (animation) running.current.add(animation);
    }
    tops.current = now;
    if (now.size === byId.size) return;
    const frame = requestAnimationFrame(() => {
      tops.current = measure();
    });
    return () => cancelAnimationFrame(frame);
  }, [order]);
  useLayoutEffect(
    () => () => {
      for (const animation of running.current) animation.cancel();
      running.current.clear();
    },
    [],
  );
}

function slide(
  row: HTMLElement,
  dy: number,
  lifted: boolean,
): Animation | undefined {
  const style = getComputedStyle(row);
  const token = (name: string) => style.getPropertyValue(`--pb-motion-${name}`);
  const duration = milliseconds(
    token(lifted ? "duration-lift" : "duration-slide"),
  );
  if (duration === 0 || typeof row.animate !== "function") return;
  const easing = token("easing-standard").trim() || "ease";
  if (!lifted) {
    return row.animate(
      [{ transform: `translateY(${dy}px)` }, { transform: "translateY(0)" }],
      { duration, easing },
    );
  }
  // Over the row it passes, on the sheet's ground, so the two never show through each other.
  const above = {
    position: "relative",
    zIndex: 1,
    background: "var(--pb-color-raised)",
    borderRadius: "var(--pb-radius-control)",
  };
  return row.animate(
    [
      { ...above, transform: `translateY(${dy}px) scale(1)` },
      {
        ...above,
        transform: `translateY(${dy / 2}px) scale(1.03)`,
        boxShadow: "var(--pb-shadow-menu)",
        offset: 0.5,
      },
      { ...above, transform: "translateY(0) scale(1)" },
    ],
    { duration, easing },
  );
}
