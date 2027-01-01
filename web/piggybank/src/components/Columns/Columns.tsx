import type { ReactNode } from "react";
import styles from "./Columns.module.css";

export type ColumnsProps = {
  children: ReactNode;
};

/**
 * Its children as two equal columns when there is room, each child one column; below 52rem they
 * stack as blocks.
 */
export function Columns({ children }: ColumnsProps) {
  return (
    <div className={styles.root}>
      <div className={styles.columns}>{children}</div>
    </div>
  );
}
