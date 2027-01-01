import {
  type FocusEvent,
  type InputEvent,
  type InputHTMLAttributes,
  useInsertionEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

/**
 * The message a field shows: the form's own error, else the browser's message once the field was left, or none.
 */
export function fieldMessage(
  error?: string,
  shown?: string,
): string | undefined {
  return error ?? (shown || undefined);
}

/** The ids that describe a field: its hint and its message, whichever it has. */
export function describedBy(
  id: string,
  hint?: string,
  message?: string,
): string | undefined {
  return (
    [hint && `${id}-hint`, message && `${id}-error`]
      .filter(Boolean)
      .join(" ") || undefined
  );
}

/**
 * The browser's own message for a field left with a value it refuses, and the handlers that show and clear it: on
 * blur it shows the message of a field that is not empty and invalid, then clears the custom validity that
 * checkValidity() fired; on input it clears the message once the field is valid. Both compose the caller's handlers.
 * A controlled field whose parent replaces its value without an input event of the field clears its custom validity
 * and shown message, so that the field's own rules apply again when it is left or sent; the custom validity clears
 * before a sibling Submit reads the form in its layout effect.
 */
export function useValidityMessage({
  onBlur,
  onInput,
  value,
}: Pick<InputHTMLAttributes<HTMLInputElement>, "onBlur" | "onInput"> & {
  value?: string;
} = {}) {
  const [shown, setShown] = useState("");
  const field = useRef<HTMLInputElement>(null);
  const previous = useRef(value);
  const typed = useRef<string | null>(null);
  const replaced = useRef(false);
  // An insertion effect runs before every layout effect, so a sibling Submit's layout effect reads the form after the
  // custom validity is cleared.
  useInsertionEffect(() => {
    const changed = value !== previous.current;
    previous.current = value;
    if (!changed) return;
    if (typed.current === value) {
      typed.current = null;
      return;
    }
    typed.current = null;
    field.current?.setCustomValidity("");
    replaced.current = true;
  });
  useLayoutEffect(() => {
    if (!replaced.current) return;
    replaced.current = false;
    setShown("");
  });
  return {
    shown,
    ref: field,
    onBlur: (e: FocusEvent<HTMLInputElement>) => {
      onBlur?.(e);
      const field = e.currentTarget;
      const refused = field.value !== "" && !field.checkValidity();
      setShown(refused ? field.validationMessage : "");
      // The message checkValidity() fired must not outlive it: a custom one keeps the field invalid once it is
      // corrected, and the submit button reads validity before this field's own onInput clears it.
      field.setCustomValidity("");
    },
    onInput: (e: InputEvent<HTMLInputElement>) => {
      typed.current = e.currentTarget.value;
      onInput?.(e);
      if (shown && e.currentTarget.validity.valid) setShown("");
    },
  };
}
