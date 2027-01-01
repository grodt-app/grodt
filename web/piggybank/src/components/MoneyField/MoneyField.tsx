import { decimalExample, decimalPattern } from "#internal/decimal";
import { TextField } from "../TextField/TextField";

export type MoneyFieldProps = {
  name: string;
  label: string;
  hint?: string;
  defaultValue?: string;
  error?: string;
  required?: boolean;
  locale: string;
  formatMessage: (example: string) => string;
};

/**
 * A labelled amount input that takes only a decimal in the user's number format, such as 12.50 or 12,50, with up to
 * 8 decimals. Read its value with a decimal reader, never as a number; defaultValue is given in that format. A value
 * the browser refuses says the caller's formatMessage, with the locale's own example.
 */
export function MoneyField({
  name,
  label,
  hint,
  defaultValue,
  error,
  required = false,
  locale,
  formatMessage,
}: MoneyFieldProps) {
  const example = decimalExample(locale);
  return (
    <TextField
      name={name}
      label={label}
      hint={hint}
      defaultValue={defaultValue}
      error={error}
      required={required}
      inputMode="decimal"
      autoComplete="off"
      pattern={decimalPattern(locale, 8)}
      onInvalid={(e) =>
        e.currentTarget.setCustomValidity(formatMessage(example))
      }
      onInput={(e) => e.currentTarget.setCustomValidity("")}
    />
  );
}
