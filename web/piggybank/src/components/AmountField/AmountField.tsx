import type { ReactNode } from "react";
import { decimalExample, decimalPattern } from "#internal/decimal";
import {
  describedBy,
  fieldMessage,
  useValidityMessage,
} from "#internal/validity";
import styles from "./AmountField.module.css";

export type AmountFieldProps = {
  name: string;
  label: string;
  defaultValue?: string;
  value?: string;
  onChange?: (value: string) => void;
  required?: boolean;
  error?: string;
  locale: string;
  formatMessage: (example: string) => string;
  currency: ReactNode;
};

/**
 * The amount as a page's headline: a large centred input over a rule that turns ink on focus, with the currency the
 * caller gives under it. A value the browser refuses says the caller's formatMessage, with the locale's own example. Its
 * value may be controlled through value and onChange.
 */
export function AmountField({
  name,
  label,
  defaultValue,
  value,
  onChange,
  required = false,
  error,
  locale,
  formatMessage,
  currency,
}: AmountFieldProps) {
  const id = `field-${name}`;
  const example = decimalExample(locale);
  const validity = useValidityMessage({
    value,
    onInput: (e) => e.currentTarget.setCustomValidity(""),
  });
  const message = fieldMessage(error, validity.shown);
  const controlled = value !== undefined;
  return (
    <div className={styles.root}>
      <label className={styles.label} htmlFor={id}>
        {label}
      </label>
      <input
        ref={validity.ref}
        id={id}
        name={name}
        className={styles.input}
        inputMode="decimal"
        autoComplete="off"
        required={required}
        placeholder="0"
        pattern={decimalPattern(locale, 8)}
        defaultValue={controlled ? undefined : defaultValue}
        value={controlled ? value : undefined}
        onChange={
          controlled && onChange
            ? (e) => onChange(e.currentTarget.value)
            : undefined
        }
        aria-invalid={message ? true : undefined}
        aria-describedby={describedBy(id, undefined, message)}
        onInvalid={(e) =>
          e.currentTarget.setCustomValidity(formatMessage(example))
        }
        onBlur={validity.onBlur}
        onInput={validity.onInput}
      />
      <div className={styles.rule} />
      {currency}
      {message && (
        <p id={`${id}-error`} className={styles.error}>
          {message}
        </p>
      )}
    </div>
  );
}
