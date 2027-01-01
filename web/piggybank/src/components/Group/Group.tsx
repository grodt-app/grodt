import type { ReactNode } from "react";
import styles from "./Group.module.css";

export type GroupProps = {
  title?: string;
  note?: string;
  children: ReactNode;
};

/**
 * A raised card of grouped rows, with an optional heading above and note under it. The group keeps --pb-space-base
 * from what is above and below it.
 */
export function Group({ title, note, children }: GroupProps) {
  return (
    <div className={styles.group}>
      {title !== undefined && <p className={styles.title}>{title}</p>}
      <div className={styles.root}>{children}</div>
      {note !== undefined && <p className={styles.note}>{note}</p>}
    </div>
  );
}
