import type { ReactNode } from "react";
import styles from "./Badge.module.css";

export type BadgeProps = {
  stale?: boolean;
  children: ReactNode;
};

/** A small hairline mark after a row's second line. */
export function Badge({ stale = false, children }: BadgeProps) {
  return (
    <span className={styles.root} data-stale={stale}>
      {children}
    </span>
  );
}
