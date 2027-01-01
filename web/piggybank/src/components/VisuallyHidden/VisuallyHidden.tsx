import type { ReactNode } from "react";
import styles from "./VisuallyHidden.module.css";

export type VisuallyHiddenProps = {
  /** "status" or "alert" announces it when it appears, such as a moved row's new position. */
  role?: "status" | "alert";
  children: ReactNode;
};

/** Content for a screen reader only, hidden on screen. */
export function VisuallyHidden({ role, children }: VisuallyHiddenProps) {
  return (
    <span className={styles.root} role={role}>
      {children}
    </span>
  );
}
