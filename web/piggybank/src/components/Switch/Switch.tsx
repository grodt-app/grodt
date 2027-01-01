import styles from "./Switch.module.css";

export type SwitchProps = {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  name?: string;
  disabled?: boolean;
  describedBy?: string;
  invalid?: boolean;
};

/** An on/off setting, named for a screen reader; named name, its checkbox takes part in its form's data. */
export function Switch({
  checked,
  onChange,
  label,
  name,
  disabled = false,
  describedBy,
  invalid = false,
}: SwitchProps) {
  return (
    <input
      className={styles.root}
      type="checkbox"
      name={name}
      // biome-ignore lint/a11y/useAriaPropsForRole: a checkbox exposes its checked state by itself
      role="switch"
      aria-label={label}
      aria-describedby={describedBy}
      aria-invalid={invalid ? true : undefined}
      checked={checked}
      disabled={disabled}
      onChange={(event) => onChange(event.target.checked)}
    />
  );
}
