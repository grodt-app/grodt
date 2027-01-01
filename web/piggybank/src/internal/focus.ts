import { useEffect, useRef } from "react";

/**
 * A ref for a form: focuses its first invalid field when an error arrives after it has mounted, and
 * its first field on mount when focusFirst asks (as in Settings, which has several forms).
 */
export function useFormFocus(error: Error | null, focusFirst = true) {
  const form = useRef<HTMLFormElement>(null);
  const mounted = useRef(false);
  const last = useRef(error);
  useEffect(() => {
    const first = !mounted.current;
    mounted.current = true;
    const arrived = !first && error !== null && error !== last.current;
    last.current = error;
    if (arrived) {
      form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
    } else if (first && focusFirst) {
      form.current?.querySelector<HTMLElement>("input, select")?.focus();
    }
  }, [error, focusFirst]);
  return form;
}
