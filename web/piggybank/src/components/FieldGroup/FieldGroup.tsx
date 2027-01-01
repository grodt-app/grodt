import type { ReactNode } from "react";
import { Text } from "../Text/Text";
import styles from "./FieldGroup.module.css";

export type FieldGroupProps = {
  title: string;
  note?: string;
  children: ReactNode;
};

/** A group of related fields, under its legend, with an optional note above them. */
export function FieldGroup({ title, note, children }: FieldGroupProps) {
  return (
    <fieldset className={styles.root}>
      <legend className={styles.legend}>{title}</legend>
      {note !== undefined && (
        <Text variant="label" tone="muted">
          {note}
        </Text>
      )}
      {children}
    </fieldset>
  );
}
