import {
  type ReactNode,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Icon, type IconName } from "../Icon/Icon";
import styles from "./InfoPopover.module.css";

export type InfoPopoverProps = {
  label: string;
  title: string;
  chip?: string;
  icon?: IconName;
  children: ReactNode;
};

/**
 * A small button, an info icon or a chip, that opens a card under it: a title and its children.
 * Escape and a tap outside close it.
 */
export function InfoPopover({
  label,
  title,
  chip,
  icon = "info",
  children,
}: InfoPopoverProps) {
  const cardId = useId();
  const titleId = useId();
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const card = useRef<HTMLDivElement>(null);

  // The card floats free of the header, so it is placed under the button by hand.
  useLayoutEffect(() => {
    if (!open) return;
    const b = button.current?.getBoundingClientRect();
    const c = card.current?.getBoundingClientRect();
    if (!b || !c) return;
    const most = document.documentElement.clientWidth - c.width - 16;
    const left = Math.max(Math.min(b.left, most), 16);
    card.current?.style.setProperty("top", `${b.bottom + 4}px`);
    card.current?.style.setProperty("left", `${left}px`);
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const close = () => setOpen(false);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        close();
        button.current?.focus();
      }
    };
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Node;
      if (card.current?.contains(target) || button.current?.contains(target))
        return;
      close();
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onPointer);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPointer);
    };
  }, [open]);

  return (
    <>
      <button
        ref={button}
        className={styles.button}
        data-variant={chip ? "chip" : "icon"}
        data-open={open}
        type="button"
        aria-label={chip ? undefined : label}
        aria-expanded={open}
        aria-controls={cardId}
        onClick={() => setOpen(!open)}
      >
        <Icon name={icon} size={chip ? "tick" : "icon-small"} />
        {chip}
      </button>
      <div
        ref={card}
        id={cardId}
        className={styles.card}
        role="dialog"
        aria-labelledby={titleId}
        hidden={!open}
      >
        <p id={titleId} className={styles.title}>
          {title}
        </p>
        {children}
      </div>
    </>
  );
}
