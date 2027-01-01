import { usePointerFocus } from "#internal/pointerFocus";
import { describedBy, fieldMessage } from "#internal/validity";
import { Icon } from "../Icon/Icon";
import styles from "./SelectField.module.css";

export type SelectFieldProps = {
  name: string;
  label: string;
  options: [string, string][];
  hint?: string;
  error?: string;
  defaultValue?: string;
  value?: string;
  onChange?: (value: string) => void;
  required?: boolean;
  disabled?: boolean;
  /**
   * "default" is the labelled field; "pill" is a compact rounded select, its label kept for a screen
   * reader, such as a currency under an amount.
   */
  variant?: "default" | "pill";
};

/**
 * A labelled native select of options (value and label), with an optional hint and error under it, tied to it. Its
 * focus ring follows the keyboard, not a pointer press.
 */
export function SelectField({
  name,
  label,
  options,
  hint,
  error,
  defaultValue,
  value,
  onChange,
  required = false,
  disabled = false,
  variant = "default",
}: SelectFieldProps) {
  const id = `field-${name}`;
  const pointerFocus = usePointerFocus();
  const message = fieldMessage(error);
  const described = describedBy(id, hint, message);
  const controlled = value !== undefined;
  return (
    <div className={styles.root} data-variant={variant}>
      <label className={styles.label} htmlFor={id}>
        {label}
      </label>
      <div className={styles.control}>
        <select
          id={id}
          name={name}
          className={styles.select}
          defaultValue={controlled ? undefined : defaultValue}
          value={controlled ? value : undefined}
          onChange={
            controlled && onChange
              ? (e) => onChange(e.currentTarget.value)
              : undefined
          }
          required={required}
          disabled={disabled}
          aria-invalid={message ? true : undefined}
          aria-describedby={described}
          {...pointerFocus}
        >
          {options.map(([optionValue, text]) => (
            <option key={optionValue} value={optionValue}>
              {text}
            </option>
          ))}
        </select>
        <span className={styles.chevron}>
          <Icon name="chevron-down" size="tick" />
        </span>
      </div>
      {hint && (
        <p id={`${id}-hint`} className={styles.hint}>
          {hint}
        </p>
      )}
      {message && (
        <p id={`${id}-error`} className={styles.error}>
          {message}
        </p>
      )}
    </div>
  );
}
