import type { ReactNode } from "react";
import styles from "./AvatarPreview.module.css";

export type AvatarPreviewProps = {
  avatar: ReactNode;
  name: string;
  placeholder: string;
};

/** The large avatar over the name as typed, or a placeholder while it is empty. */
export function AvatarPreview({
  avatar,
  name,
  placeholder,
}: AvatarPreviewProps) {
  const typed = name.trim();
  return (
    <div className={styles.root} aria-hidden="true">
      {avatar}
      <span className={styles.name} data-placeholder={typed === ""}>
        {typed || placeholder}
      </span>
    </div>
  );
}
