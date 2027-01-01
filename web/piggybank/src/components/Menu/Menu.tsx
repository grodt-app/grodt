import { useEffect, useId, useRef, useState } from "react";
import { useLabels } from "#internal/context";
import { returnFocus } from "#internal/pointerFocus";
import { Icon, type IconName } from "../Icon/Icon";
import { IconButton } from "../IconButton/IconButton";
import styles from "./Menu.module.css";

export type MenuItem = {
  label: string;
  onSelect: () => void;
  tone?: "default" | "danger";
  checked?: boolean;
  end?: { icon: IconName; label: string };
};

export type MenuProps = {
  items: MenuItem[];
  /** The button's icon, default "more". */
  icon?: IconName;
  /** The button's accessible name and tooltip, default the provider's "More". */
  label?: string;
  /** A small muted line at the top of the popover. */
  title?: string;
};

/**
 * A button, "more" unless given another icon, over a popover of actions or of choices,
 * placed under the button. An item with `checked` is a menu radio, its state given;
 * `end` puts an icon at its far end. Choosing an item closes the popover, returns focus
 * to the button, then calls its `onSelect`. Escape and a click outside close it too.
 */
export function Menu({ items, icon = "more", label, title }: MenuProps) {
  const labels = useLabels();
  const menuId = useId();
  const [open, setOpen] = useState(false);
  const more = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = () => setOpen(false);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        close();
        returnFocus(more.current);
      }
    };
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Node;
      if (menu.current?.contains(target) || more.current?.contains(target))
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

  const toggle = () => {
    // The popover floats free of the header, so it is placed under the button by hand.
    const r = more.current?.getBoundingClientRect();
    if (r) {
      menu.current?.style.setProperty("top", `${r.bottom + 4}px`);
      menu.current?.style.setProperty(
        "right",
        `${document.documentElement.clientWidth - r.right}px`,
      );
    }
    setOpen(!open);
  };

  return (
    <>
      <IconButton
        ref={more}
        icon={icon}
        label={label ?? labels.more}
        expanded={open}
        onPress={toggle}
      />
      <div ref={menu} id={menuId} className={styles.menu} hidden={!open}>
        {title !== undefined && <div className={styles.title}>{title}</div>}
        {items.map((item) => {
          const choose = () => {
            setOpen(false);
            returnFocus(more.current);
            item.onSelect();
          };
          const content = (
            <>
              {item.label}
              {item.end !== undefined && (
                <Icon name={item.end.icon} size="tick" label={item.end.label} />
              )}
            </>
          );
          return item.checked === undefined ? (
            <button
              key={item.label}
              type="button"
              data-tone={item.tone ?? "default"}
              data-end={item.end === undefined ? undefined : "true"}
              onClick={choose}
            >
              {content}
            </button>
          ) : (
            <button
              key={item.label}
              type="button"
              role="menuitemradio"
              aria-checked={item.checked}
              data-tone={item.tone ?? "default"}
              data-end={item.end === undefined ? undefined : "true"}
              onClick={choose}
            >
              {content}
            </button>
          );
        })}
      </div>
    </>
  );
}
