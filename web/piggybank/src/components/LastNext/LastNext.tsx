import type { ReactNode } from "react";
import { useLabels } from "#internal/context";
import { Inline } from "../Inline/Inline";
import { Spinner } from "../Spinner/Spinner";
import { Stack } from "../Stack/Stack";
import { Text } from "../Text/Text";
import styles from "./LastNext.module.css";

export type LastNextItem = {
  label: string;
  value: string;
  line?: string;
  lineTone?: "default" | "danger";
  busy?: boolean;
};

export type LastNextNote = {
  text: ReactNode;
  tone?: "default" | "danger";
};

export type LastNextProps = {
  label: string;
  items: [LastNextItem, LastNextItem];
  notes?: LastNextNote[];
  action?: ReactNode;
};

/**
 * A screen's state as two facts side by side, such as its last and next backup: each a
 * muted label over a value and one line, then its notes and an action behind a hairline.
 */
export function LastNext({ label, items, notes, action }: LastNextProps) {
  const labels = useLabels();
  return (
    <section className={styles.root} role="status" aria-label={label}>
      <div className={styles.columns}>
        {items.map((item) => (
          <div key={item.label} className={styles.column}>
            <Text variant="label" tone="muted">
              {item.label}
            </Text>
            <Inline gap="sm">
              {item.busy && (
                <Spinner label={labels.loading} size="icon-small" />
              )}
              <Text variant="headline">{item.value}</Text>
            </Inline>
            {item.line && (
              <Text
                variant="label"
                tone={item.lineTone === "danger" ? "danger" : "muted"}
              >
                {item.line}
              </Text>
            )}
          </div>
        ))}
      </div>
      {notes && notes.length > 0 && (
        <div className={styles.notes}>
          <Stack gap="xs">
            {notes.map((note, index) => (
              <Text
                // biome-ignore lint/suspicious/noArrayIndexKey: notes are positional, and two may say the same thing
                key={index}
                variant="label"
                tone={note.tone === "danger" ? "danger" : "muted"}
              >
                {note.text}
              </Text>
            ))}
          </Stack>
        </div>
      )}
      {action && <div className={styles.action}>{action}</div>}
    </section>
  );
}
