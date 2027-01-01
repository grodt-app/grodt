import type { ReactNode } from "react";
import styles from "./Heading.module.css";

export type HeadingProps = {
  level: 1 | 2 | 3;
  /** "label" is the small, quiet heading of a group, whatever the level. */
  variant?: "default" | "label";
  tone?: "default" | "muted";
  truncate?: boolean;
  children: ReactNode;
};

const tags = { 1: "h1", 2: "h2", 3: "h3" } as const;

/** A section or page title, at one of the three heading levels, or a group's small muted title. */
export function Heading({
  level,
  variant = "default",
  tone = "default",
  truncate = false,
  children,
}: HeadingProps) {
  const Tag = tags[level];
  return (
    <Tag
      className={styles.root}
      data-level={level}
      data-variant={variant}
      data-tone={tone}
      data-truncate={truncate}
    >
      {children}
    </Tag>
  );
}
