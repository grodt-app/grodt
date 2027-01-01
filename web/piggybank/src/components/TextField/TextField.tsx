import type { FormEvent } from "react";
import {
  describedBy,
  fieldMessage,
  useValidityMessage,
} from "#internal/validity";
import styles from "./TextField.module.css";

export type TextFieldProps = {
  name: string;
  label: string;
  hint?: string;
  error?: string;
  type?:
    | "text"
    | "password"
    | "number"
    | "email"
    | "url"
    | "time"
    | "search"
    | "date";
  /** The language the browser writes a date in, such as the user's. */
  lang?: string;
  defaultValue?: string;
  value?: string;
  onChange?: (value: string) => void;
  required?: boolean;
  autoComplete?: string;
  autoCapitalize?: "off" | "none" | "characters" | "words" | "sentences";
  spellCheck?: boolean;
  placeholder?: string;
  min?: string | number;
  max?: string | number;
  step?: string | number;
  pattern?: string;
  inputMode?:
    | "none"
    | "text"
    | "decimal"
    | "numeric"
    | "tel"
    | "search"
    | "email"
    | "url";
  minLength?: number;
  maxLength?: number;
  readOnly?: boolean;
  disabled?: boolean;
  autoFocus?: boolean;
  onInput?: (e: FormEvent<HTMLInputElement>) => void;
  onInvalid?: (e: FormEvent<HTMLInputElement>) => void;
};

/**
 * A labelled text input, with an optional hint and error under it, both tied to the input. A value the browser
 * refuses also shows its message, once the input is left; the error the form gives wins over it.
 */
export function TextField({
  name,
  label,
  hint,
  error,
  type = "text",
  lang,
  defaultValue,
  value,
  onChange,
  required = false,
  autoComplete,
  autoCapitalize,
  spellCheck,
  placeholder,
  min,
  max,
  step,
  pattern,
  inputMode,
  minLength,
  maxLength,
  readOnly = false,
  disabled = false,
  autoFocus = false,
  onInput,
  onInvalid,
}: TextFieldProps) {
  const validity = useValidityMessage({ value, onInput });
  const id = `field-${name}`;
  const message = fieldMessage(error, validity.shown);
  const described = describedBy(id, hint, message);
  const controlled = value !== undefined;
  return (
    <div className={styles.field}>
      <label className={styles.label} htmlFor={id}>
        {label}
      </label>
      <input
        ref={validity.ref}
        id={id}
        name={name}
        className={styles.input}
        type={type}
        lang={lang}
        defaultValue={controlled ? undefined : defaultValue}
        value={controlled ? value : undefined}
        onChange={
          controlled && onChange
            ? (e) => onChange(e.currentTarget.value)
            : undefined
        }
        required={required}
        autoComplete={autoComplete}
        autoCapitalize={autoCapitalize}
        spellCheck={spellCheck}
        placeholder={placeholder}
        min={min}
        max={max}
        step={step}
        pattern={pattern}
        inputMode={inputMode}
        minLength={minLength}
        maxLength={maxLength}
        readOnly={readOnly}
        disabled={disabled}
        // biome-ignore lint/a11y/noAutofocus: the caller asks for the focus, as on a search box.
        autoFocus={autoFocus}
        aria-invalid={message ? true : undefined}
        aria-describedby={described}
        onBlur={validity.onBlur}
        onInput={validity.onInput}
        onInvalid={onInvalid}
      />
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
