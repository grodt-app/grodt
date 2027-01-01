import { useId } from "react";
import { Icon } from "../Icon/Icon";
import styles from "./SearchField.module.css";

export type SearchFieldProps = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  maxLength?: number;
  autoFocus?: boolean;
};

/** The search box, with its magnifier inside and its label for a screen reader only. */
export function SearchField({
  label,
  value,
  onChange,
  placeholder,
  maxLength,
  autoFocus = false,
}: SearchFieldProps) {
  const id = useId();
  return (
    <div className={styles.root}>
      <Icon name="search" size="icon-small" />
      <label className={styles.label} htmlFor={id}>
        {label}
      </label>
      <input
        id={id}
        type="search"
        className={styles.input}
        value={value}
        onChange={(e) => onChange(e.currentTarget.value)}
        placeholder={placeholder}
        maxLength={maxLength}
        autoComplete="off"
        // biome-ignore lint/a11y/noAutofocus: the caller asks for the focus, as a picker does.
        autoFocus={autoFocus}
      />
    </div>
  );
}
