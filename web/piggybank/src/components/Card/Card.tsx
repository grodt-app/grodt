import type { ReactNode } from "react";
import styles from "./Card.module.css";

export type CardProps = {
  padded?: boolean;
  children: ReactNode;
};

/** The app's card surface: a panel; its children set by side padding. */
export function Card({ padded = false, children }: CardProps) {
  return (
    <div className={styles.root} data-padded={padded}>
      {children}
    </div>
  );
}
