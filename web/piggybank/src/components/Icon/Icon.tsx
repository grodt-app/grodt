import { icons } from "#internal/icons";
import styles from "./Icon.module.css";

/** Every line icon of the app, as the registry's names. */
export type IconName = keyof typeof icons;

export type IconProps = {
  name: IconName;
  size?: "icon" | "icon-small" | "tick";
  label?: string;
};

/** One line icon, decorative unless it has a label. */
export function Icon({ name, size = "icon", label }: IconProps) {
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
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : "true"}
    >
      {icons[name].map((d) => (
        <path key={d} d={d} />
      ))}
    </svg>
  );
}
