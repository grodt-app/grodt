import type { ReactNode, Ref } from "react";
import { useLinkClick } from "#internal/navigate";
import styles from "./Button.module.css";

export type ButtonProps = {
  variant?: "primary" | "action" | "secondary" | "danger" | "text";
  wide?: boolean;
  type?: "button" | "submit";
  to?: string;
  ref?: Ref<HTMLButtonElement>;
  onPress?: () => void;
  disabled?: boolean;
  pending?: boolean;
  label?: string;
  describedBy?: string;
  children: ReactNode;
};

/** A button in one of the design's five variants, or a link shaped like one. */
export function Button({
  variant = "action",
  wide = false,
  type = "button",
  to,
  ref,
  onPress,
  disabled = false,
  pending = false,
  label,
  describedBy,
  children,
}: ButtonProps) {
  const onClick = useLinkClick(to ?? "");
  const shared = {
    className: styles.root,
    "data-variant": variant,
    "data-wide": wide,
    "aria-label": label,
    "aria-describedby": describedBy,
  };
  if (to !== undefined) {
    return (
      <a {...shared} href={to} onClick={onClick}>
        {children}
      </a>
    );
  }
  return (
    <button
      {...shared}
      ref={ref}
      type={type}
      disabled={disabled || pending}
      aria-busy={pending ? "true" : undefined}
      onClick={onPress}
    >
      {children}
    </button>
  );
}
