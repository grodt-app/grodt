import { useId } from "react";
import styles from "./RadioList.module.css";

export type RadioListProps = {
  legend: string;
  name: string;
  value: string;
  options: [string, string][];
  onChange: (value: string) => void;
  /** Makes the group one that its form must have an answer to. */
  required?: boolean;
  /** The form's error for the group, under its rows and tied to it. */
  error?: string;
};

/** A group of radio rows under its legend: one choice of options, with an optional error under them. */
export function RadioList({
  legend,
  name,
  value,
  options,
  onChange,
  required = false,
  error,
}: RadioListProps) {
  const errorId = useId();
  return (
    <fieldset
      className={styles.root}
      aria-describedby={error !== undefined ? errorId : undefined}
    >
      <legend className={styles.legend}>{legend}</legend>
      {options.map(([optionValue, label]) => (
        <label key={optionValue} className={styles.row}>
          <input
            type="radio"
            name={name}
            value={optionValue}
            checked={optionValue === value}
            required={required}
            onChange={() => onChange(optionValue)}
          />
          <span>{label}</span>
        </label>
      ))}
      {error !== undefined && (
        <p className={styles.error} id={errorId}>
          {error}
        </p>
      )}
    </fieldset>
  );
}
