import type { ReactNode } from "react";
import { useFormFocus } from "#internal/focus";
import styles from "./Form.module.css";

export type FormProps = {
  onSubmit: (data: FormData, form: HTMLFormElement) => void;
  /** Followed as its fields change, for a form whose answer depends on what is typed. */
  onChange?: (data: FormData, form: HTMLFormElement) => void;
  error?: Error | null;
  focusFirst?: boolean;
  label?: string;
  /** Leaves the browser's own field checks to the form's submit, as a live form without one does. */
  noValidate?: boolean;
  children: ReactNode;
};

/**
 * A form that hands its values to onSubmit, follows them with onChange, focuses the field to correct after an error,
 * and focuses its first field only when focusFirst asks.
 */
export function Form({
  onSubmit,
  onChange,
  error = null,
  focusFirst = false,
  label,
  noValidate = false,
  children,
}: FormProps) {
  const form = useFormFocus(error, focusFirst);
  return (
    <form
      ref={form}
      aria-label={label}
      noValidate={noValidate}
      className={styles.root}
      onChange={
        onChange
          ? (e) => onChange(new FormData(e.currentTarget), e.currentTarget)
          : undefined
      }
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(new FormData(e.currentTarget), e.currentTarget);
      }}
    >
      {children}
    </form>
  );
}
