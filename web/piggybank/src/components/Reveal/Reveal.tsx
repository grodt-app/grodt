import { type ReactNode, useEffect, useRef, useState } from "react";
import { Icon } from "../Icon/Icon";
import styles from "./Reveal.module.css";

export type RevealProps = {
  label: string;
  /** A form field the reveal stands in for while closed, with an empty value, so the form compares unchanged. */
  hiddenField?: string;
  children: ReactNode;
};

/** A text button that, once pressed, is replaced by its children and moves the focus into them. */
export function Reveal({ label, hiddenField, children }: RevealProps) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    box.current?.querySelector<HTMLElement>("input, select")?.focus();
  }, [open]);

  if (!open) {
    return (
      <>
        <button
          type="button"
          className={styles.button}
          onClick={() => setOpen(true)}
        >
          <Icon name="plus" size="tick" />
          {label}
        </button>
        {hiddenField !== undefined && (
          <input type="hidden" name={hiddenField} value="" />
        )}
      </>
    );
  }
  return <div ref={box}>{children}</div>;
}
