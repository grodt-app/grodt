import type { ReactNode } from "react";
import { useLabels } from "#internal/context";
import { Button } from "../Button/Button";
import { Card } from "../Card/Card";
import { Heading } from "../Heading/Heading";
import { IconButton } from "../IconButton/IconButton";
import { Inline } from "../Inline/Inline";
import { Skeleton } from "../Skeleton/Skeleton";
import { Text } from "../Text/Text";
import styles from "./Section.module.css";

export type SectionProps = {
  title?: string;
  /** The region's accessible name, when it is not its title. */
  label?: string;
  /** A mark after the heading, such as "Plugin". */
  badge?: ReactNode;
  state?: "loading" | "error" | "empty" | "ready";
  errorLine?: string;
  emptyLine?: string;
  onRetry?: () => void;
  onAdd?: () => void;
  addLabel?: string;
  emptyAddLabel?: string;
  actions?: ReactNode;
  framed?: boolean;
  /** Marks the section busy while its content changes in place, such as a live form answering again. */
  busy?: boolean;
  children?: ReactNode;
};

/**
 * A section of a screen: a small heading over one card. Without a title it is the card
 * alone, its region named by label. Its state picks what the card holds: a skeleton, a
 * line with Retry, a line with Add, or its children. emptyAddLabel names the empty line's
 * Add button, or addLabel when it is not given; addLabel also names the Add button in the
 * heading.
 */
export function Section({
  title,
  label,
  badge,
  state = "ready",
  errorLine,
  emptyLine,
  onRetry,
  onAdd,
  addLabel,
  emptyAddLabel,
  actions,
  framed = true,
  busy = false,
  children,
}: SectionProps) {
  const labels = useLabels();
  let body = children;
  if (state === "loading") body = <Skeleton label={labels.loading} />;
  else if (state === "error")
    body = (
      <div className={styles.line}>
        <Text>{errorLine ?? labels.error}</Text>
        <Button onPress={onRetry}>{labels.retry}</Button>
      </div>
    );
  else if (state === "empty")
    body = (
      <div className={styles.line}>
        <Text>{emptyLine}</Text>
        {onAdd && <Button onPress={onAdd}>{emptyAddLabel ?? addLabel}</Button>}
      </div>
    );
  return (
    <section
      className={styles.root}
      aria-label={label ?? title}
      aria-busy={state === "loading" || busy ? "true" : undefined}
      data-framed={framed}
    >
      {title !== undefined && (
        <div className={styles.head}>
          <Heading level={2}>
            {title}
            {badge !== undefined && (
              <span className={styles.badge}>{badge}</span>
            )}
          </Heading>
          {state === "ready" && (actions || addLabel) && (
            <Inline gap="sm">
              {actions}
              {addLabel && (
                <IconButton icon="plus" label={addLabel} onPress={onAdd} />
              )}
            </Inline>
          )}
        </div>
      )}
      {framed ? <Card>{body}</Card> : body}
    </section>
  );
}
