import type { ReactNode } from "react";
import { Heading } from "../Heading/Heading";
import styles from "./AuthPage.module.css";

export type AuthPageProps = {
  appName: string;
  logoSrc: string;
  title: string;
  children: ReactNode;
};

/** A screen shown without the navigation, such as login: the app's logo and name over one card. */
export function AuthPage({ appName, logoSrc, title, children }: AuthPageProps) {
  return (
    <main className={styles.root}>
      <p className={styles.brand}>
        <img className={styles.logo} src={logoSrc} alt="" />
        {appName}
      </p>
      <div className={styles.sheet}>
        <div className={styles.title}>
          <Heading level={1}>{title}</Heading>
        </div>
        {children}
      </div>
    </main>
  );
}
