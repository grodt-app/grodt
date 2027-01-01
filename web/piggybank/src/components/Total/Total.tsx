import styles from "./Total.module.css";

export type TotalProps = {
  label: string;
  value?: string;
};

/**
 * A labelled amount on one line, such as a trade's computed total, which a screen reader announces
 * when it changes. Without a value it is still a status, and empty.
 */
export function Total({ label, value }: TotalProps) {
  return (
    <div className={styles.root} role="status">
      {value !== undefined && (
        <>
          <span className={styles.label}>{label}</span>
          <span className={styles.value}>{value}</span>
        </>
      )}
    </div>
  );
}
