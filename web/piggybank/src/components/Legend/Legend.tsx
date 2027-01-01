import { useLinkClick } from "#internal/navigate";
import type { DonutColor } from "../Donut/Donut";
import styles from "./Legend.module.css";

export type LegendItem = {
  key: string;
  label: string;
  color: DonutColor;
  value?: string;
  /** A second value line under the value, muted, such as a slice's amount under its share. */
  second?: string;
  detail?: string;
  /** The address the row opens, as a link. */
  to?: string;
};

export type LegendProps = {
  items: LegendItem[];
};

/** One row: its swatch, label, detail and value, a link when it opens an address. */
function Row({ item }: { item: LegendItem }) {
  const onClick = useLinkClick(item.to ?? "");
  const content = (
    <>
      <span
        className={styles.swatch}
        style={{ background: `var(--pb-color-${item.color})` }}
        aria-hidden="true"
      />
      <span className={styles.label}>{item.label}</span>
      {item.detail && <span className={styles.detail}>{item.detail}</span>}
      {(item.value || item.second) && (
        <span className={styles.value}>
          {item.value && <span>{item.value}</span>}
          {item.second && <span className={styles.second}>{item.second}</span>}
        </span>
      )}
    </>
  );
  return item.to !== undefined ? (
    <a className={styles.row} href={item.to} onClick={onClick}>
      {content}
    </a>
  ) : (
    <div className={styles.row}>{content}</div>
  );
}

/** The rows beside a donut: each slice's swatch, its label, its detail and its value. */
export function Legend({ items }: LegendProps) {
  return (
    <ul className={styles.root}>
      {items.map((item) => (
        <li key={item.key}>
          <Row item={item} />
        </li>
      ))}
    </ul>
  );
}
