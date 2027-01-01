import type { ReactNode } from "react";
import { Inline } from "../Inline/Inline";
import { Stack } from "../Stack/Stack";
import { Text } from "../Text/Text";
import styles from "./Hero.module.css";

export type HeroProps = {
  label: string;
  value: string;
  badge?: ReactNode;
  lines?: ReactNode[];
  children?: ReactNode;
};

/**
 * A scope's figures today: its value large, then its chart (with the change over the range),
 * then muted lines for what the figures leave out.
 */
export function Hero({ label, value, badge, lines, children }: HeroProps) {
  return (
    <section className={styles.root} aria-label={label}>
      <Inline gap="sm">
        <Text variant="label" tone="muted">
          {label}
        </Text>
        {badge}
      </Inline>
      <div className={styles.value}>
        <Text variant="display">{value}</Text>
      </div>
      {children}
      <Stack gap="xs">
        {lines?.map((line) => (
          <Text key={String(line)} variant="label" tone="muted">
            {line}
          </Text>
        ))}
      </Stack>
    </section>
  );
}
