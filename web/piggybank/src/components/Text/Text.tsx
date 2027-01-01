import type { ReactNode, Ref } from "react";
import type { TypeStyle } from "../../tokens/tokens";
import styles from "./Text.module.css";

export type TextProps = {
  variant?: TypeStyle;
  tone?: "default" | "muted" | "danger";
  inline?: boolean;
  truncate?: boolean;
  preserveLines?: boolean;
  /** Spoken to a screen reader as it appears, such as an action's message or its error. */
  role?: "status" | "alert";
  ref?: Ref<HTMLElement>;
  children: ReactNode;
};

/** A run of text in one of the design's type styles and tones. */
export function Text({
  variant = "body",
  tone = "default",
  inline = false,
  truncate = false,
  preserveLines = false,
  role,
  ref,
  children,
}: TextProps) {
  const Tag = inline ? "span" : "p";
  return (
    <Tag
      ref={ref as Ref<HTMLParagraphElement> | undefined}
      role={role}
      className={styles.root}
      data-variant={variant}
      data-tone={tone}
      data-truncate={truncate}
      data-preserve-lines={preserveLines}
    >
      {children}
    </Tag>
  );
}
