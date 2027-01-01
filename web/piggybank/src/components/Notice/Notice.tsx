import type { ReactNode } from "react";
import { Text } from "../Text/Text";
import styles from "./Notice.module.css";

export type NoticeProps = {
  tone?: "default" | "error";
  children: ReactNode;
};

/** The muted line above a screen's sections, an error when something failed. */
export function Notice({ tone = "default", children }: NoticeProps) {
  return (
    <div
      className={styles.root}
      role={tone === "error" ? "alert" : "status"}
      data-tone={tone}
    >
      <Text tone={tone === "error" ? "danger" : "muted"}>{children}</Text>
    </div>
  );
}
