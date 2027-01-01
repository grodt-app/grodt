import type { Ref } from "react";
import { useLinkClick } from "#internal/navigate";
import { Icon, type IconName } from "../Icon/Icon";
import styles from "./IconButton.module.css";

export type IconButtonProps = {
  icon: IconName;
  label: string;
  onPress?: () => void;
  to?: string;
  tone?: "default" | "muted";
  expanded?: boolean;
  disabled?: boolean;
  ref?: Ref<HTMLButtonElement>;
};

/** A round button that holds one icon, named for a screen reader. */
export function IconButton({
  icon,
  label,
  onPress,
  to,
  tone = "default",
  expanded,
  disabled = false,
  ref,
}: IconButtonProps) {
  const onClick = useLinkClick(to ?? "");
  const content = <Icon name={icon} />;
  if (to !== undefined) {
    return (
      <a
        className={styles.root}
        data-tone={tone}
        aria-label={label}
        aria-expanded={expanded}
        title={label}
        href={to}
        onClick={onClick}
      >
        {content}
      </a>
    );
  }
  return (
    <button
      ref={ref}
      className={styles.root}
      data-tone={tone}
      type="button"
      aria-label={label}
      aria-expanded={expanded}
      title={label}
      disabled={disabled}
      onClick={onPress}
    >
      {content}
    </button>
  );
}
