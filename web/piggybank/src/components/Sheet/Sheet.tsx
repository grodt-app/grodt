import { type ReactNode, type Ref, useEffect, useId, useRef } from "react";
import { useLabels } from "#internal/context";
import { returnFocus } from "#internal/pointerFocus";
import { IconButton } from "../IconButton/IconButton";
import styles from "./Sheet.module.css";

export type SheetProps = {
  title: string;
  label?: string;
  open: boolean;
  onClose: () => void;
  onBack?: () => void;
  action?: ReactNode;
  children: ReactNode;
};

export type SheetPageProps = {
  ref?: Ref<HTMLDivElement>;
  /** Keeps the page in the dialog but out of sight, so that its fields keep what was typed. */
  hidden?: boolean;
  children: ReactNode;
};

const focusable =
  'a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])';
const nonFieldInputTypes = new Set([
  "radio",
  "checkbox",
  "button",
  "submit",
  "reset",
  "hidden",
]);

/**
 * Focuses the first focusable control of content when it is a field to type in or pick from, otherwise focuses
 * container itself, which draws no ring.
 */
function focusStart(content: HTMLElement, container: HTMLElement) {
  const first = content.querySelector<HTMLElement>(focusable);
  if (
    first instanceof HTMLTextAreaElement ||
    first instanceof HTMLSelectElement ||
    (first instanceof HTMLInputElement && !nonFieldInputTypes.has(first.type))
  ) {
    first.focus();
    return;
  }
  container.focus();
}

/**
 * A sheet: a modal dialog at the bottom on a phone and centred on a wide screen, titled title. It closes on Escape,
 * on its backdrop and on its close button, each calling onClose. While open, focus moves to its first field when the
 * body starts with one and otherwise to the sheet itself without a ring, and goes back to the element that had it when
 * it closes. A page that focuses itself draws no ring either. Its children are rendered only while it is open, so a
 * form in it starts afresh each time. Its title stays in view while the rest scrolls, as does a form's Submit (see
 * Submit.module.css), and the page behind does not scroll while it is open.
 */
export function Sheet({
  title,
  label,
  open,
  onClose,
  onBack,
  action,
  children,
}: SheetProps) {
  const labels = useLabels();
  const ref = useRef<HTMLDialogElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const close = useRef<HTMLButtonElement>(null);
  const pressedOnBackdrop = useRef(false);
  const titleId = useId();
  useEffect(() => {
    const dialog = ref.current;
    if (!open || !dialog) return;
    const opener = document.activeElement;
    dialog.showModal();
    if (body.current) focusStart(body.current, dialog);
    return () => {
      dialog.close();
      if (opener instanceof HTMLElement) returnFocus(opener);
    };
  }, [open]);
  return (
    // The sheet covers the whole dialog box, so a click on the dialog itself is a click on the backdrop; a click
    // counts only when it was pressed there too, so that a drag that selects text inside and ends outside keeps the
    // sheet. Escape is the keyboard's way to close it, handled by the dialog itself.
    // biome-ignore lint/a11y/useKeyWithClickEvents: see above
    <dialog
      ref={ref}
      className={styles.root}
      tabIndex={-1}
      aria-label={label}
      aria-labelledby={label ? undefined : titleId}
      onClose={(e) => e.target === e.currentTarget && onClose()}
      onPointerDown={(e) => {
        pressedOnBackdrop.current = e.target === e.currentTarget;
      }}
      onClick={(e) =>
        e.target === e.currentTarget && pressedOnBackdrop.current && onClose()
      }
    >
      <div className={styles.sheet}>
        <div className={styles.head}>
          {onBack && (
            <IconButton
              icon="chevron-left"
              label={labels.back}
              onPress={onBack}
            />
          )}
          <h2 id={titleId} className={styles.title}>
            {title}
          </h2>
          {action}
          <IconButton
            ref={close}
            icon="close"
            label={labels.close}
            tone="muted"
            onPress={onClose}
          />
        </div>
        <div ref={body} className={styles.body}>
          {open && children}
        </div>
      </div>
    </dialog>
  );
}

/** A drill-down page inside a sheet, with the page-in motion. */
export function SheetPage({ ref, hidden = false, children }: SheetPageProps) {
  const page = useRef<HTMLDivElement>(null);
  const setRef = (node: HTMLDivElement | null) => {
    page.current = node;
    if (typeof ref === "function") ref(node);
    else if (ref) ref.current = node;
  };
  // A page shown while the sheet is already open, or a hidden page shown, moves the focus to its first field, or
  // itself when the first control is not one.
  useEffect(() => {
    const root = page.current;
    if (!root || hidden || !root.closest("dialog")?.open) return;
    if (root.contains(document.activeElement)) return;
    focusStart(root, root);
  }, [hidden]);
  return (
    <div ref={setRef} className={styles.page} hidden={hidden} tabIndex={-1}>
      {children}
    </div>
  );
}
