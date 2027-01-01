import {
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { formSnapshot } from "#internal/snapshot";
import { Button } from "../Button/Button";
import styles from "./Submit.module.css";

export type SubmitProps = {
  pending: boolean;
  needsChange?: boolean;
  baseline?: unknown;
  danger?: boolean;
  /** Always enabled unless pending: a password manager's autofill fires no event to compare with. */
  always?: boolean;
  /** Disabled while true, such as while the form is missing something no field shows. */
  blocked?: boolean;
  children: ReactNode;
};

/**
 * A form's submit button: disabled while pending, while blocked, and until the form's fields pass the browser's own
 * constraints; with needsChange, also until they differ from how they started, or from baseline when that changes, as
 * after a save.
 */
export function Submit({
  pending,
  needsChange = false,
  baseline,
  danger = false,
  always = false,
  blocked = false,
  children,
}: SubmitProps) {
  const button = useRef<HTMLButtonElement>(null);
  const initial = useRef<string | null>(null);
  const resetTimer = useRef(0);
  const [ready, setReady] = useState(false);

  const compute = () => {
    const form = button.current?.form;
    // :invalid reads the form's validity without checkValidity(), whose invalid events set a custom message that a
    // listener on the form still sees, even after the field is corrected and React has cleared it.
    if (!form || form.matches(":invalid")) return false;
    return (
      !needsChange ||
      (initial.current !== null &&
        formSnapshot(new FormData(form)) !== initial.current)
    );
  };

  // biome-ignore lint/correctness/useExhaustiveDependencies: a new baseline starts the comparison again
  useLayoutEffect(() => {
    const form = button.current?.form;
    if (!form) return;
    initial.current = formSnapshot(new FormData(form));
    setReady(compute());
  }, [baseline]);

  useLayoutEffect(() => {
    const next = compute();
    setReady((was) => (was === next ? was : next));
  });

  useEffect(() => {
    const form = button.current?.form;
    if (!form) return;
    const update = () => setReady(compute());
    const onReset = () => {
      window.clearTimeout(resetTimer.current);
      resetTimer.current = window.setTimeout(update, 0);
    };
    form.addEventListener("input", update);
    form.addEventListener("change", update);
    form.addEventListener("reset", onReset);
    return () => {
      form.removeEventListener("input", update);
      form.removeEventListener("change", update);
      form.removeEventListener("reset", onReset);
    };
  });

  useEffect(() => () => window.clearTimeout(resetTimer.current), []);

  return (
    <div className={styles.root}>
      <Button
        ref={button}
        variant={danger ? "danger" : "primary"}
        type="submit"
        pending={pending}
        disabled={blocked || (!always && !ready)}
      >
        {children}
      </Button>
    </div>
  );
}
