import styles from "./Spinner.module.css";

export type SpinnerProps = {
  label: string;
  size?: "icon" | "icon-small";
};

/** A turning ring, with a label for a screen reader, while something loads. */
export function Spinner({ label, size = "icon" }: SpinnerProps) {
  return (
    <svg
      className={styles.root}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      style={{
        width: `var(--pb-size-${size})`,
        height: `var(--pb-size-${size})`,
      }}
      role="status"
      aria-label={label}
    >
      <path d="M12 3a9 9 0 1 0 9 9" />
    </svg>
  );
}
