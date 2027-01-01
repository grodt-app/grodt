import type { ReactNode } from "react";
import type { Space } from "../../tokens/tokens";
import styles from "./Stack.module.css";

export type StackProps = {
  gap?: Space;
  align?: "start" | "center" | "end" | "stretch";
  children: ReactNode;
};

/** A column that stacks its children, with a token-named gap. */
export function Stack({ gap = "md", align = "stretch", children }: StackProps) {
  return (
    <div
      className={styles.root}
      data-align={align}
      style={{ gap: `var(--pb-space-${gap})` }}
    >
      {children}
    </div>
  );
}
