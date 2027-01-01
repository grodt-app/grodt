import type { ReactNode } from "react";
import { useLinkClick } from "#internal/navigate";
import styles from "./Link.module.css";

export type LinkProps = {
  to: string;
  external?: boolean;
  children: ReactNode;
};

/** A link to an address of the app, followed without reloading the page; external opens a new tab. */
export function Link({ to, external, children }: LinkProps) {
  const onClick = useLinkClick(to);
  if (external) {
    return (
      <a
        className={styles.root}
        href={to}
        target="_blank"
        rel="noopener noreferrer"
      >
        {children}
      </a>
    );
  }
  return (
    <a className={styles.root} href={to} onClick={onClick}>
      {children}
    </a>
  );
}
