import type { ReactNode } from "react";
import styles from "./SumList.module.css";

export type SumListProps = {
  rows: { id: string; label: string; value: string }[];
  result: { label: string; value: ReactNode };
  note?: string;
};

/**
 * Rows of a label and an amount that add up to a result under a hairline, with an optional line
 * under it.
 */
export function SumList({ rows, result, note }: SumListProps) {
  return (
    <div className={styles.root}>
      <dl className={styles.list}>
        {rows.map((row) => (
          <div key={row.id} className={styles.row}>
            <dt className={styles.label}>{row.label}</dt>
            <dd className={styles.value}>{row.value}</dd>
          </div>
        ))}
        <div className={styles.row} data-part="result">
          <dt className={styles.label}>{result.label}</dt>
          <dd className={styles.value}>{result.value}</dd>
        </div>
      </dl>
      {note !== undefined && <p className={styles.note}>{note}</p>}
    </div>
  );
}
