import type { ReactNode } from "react";
import type { Space } from "../../tokens/tokens";
import styles from "./Inline.module.css";

export type InlineProps = {
  gap?: Space;
  align?: "start" | "center" | "end" | "baseline";
  justify?: "start" | "center" | "end" | "between";
  wrap?: boolean;
  /** Give every child an equal share of the row, such as two fields side by side. */
  even?: boolean;
  children: ReactNode;
};

/** A row that lays its children side by side, with a token-named gap. */
export function Inline({
  gap = "sm",
  align = "center",
  justify = "start",
  wrap = false,
  even = false,
  children,
}: InlineProps) {
  return (
    <div
      className={styles.root}
      data-align={align}
      data-justify={justify}
      data-wrap={wrap}
      data-even={even}
      style={{ gap: `var(--pb-space-${gap})` }}
    >
      {children}
    </div>
  );
}
