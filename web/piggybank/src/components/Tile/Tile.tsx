import { Icon, type IconName } from "../Icon/Icon";
import styles from "./Tile.module.css";

export type TileProps =
  | { icon: IconName; size?: "small" | "default" }
  | { text: string; size?: "small" | "default" };

/** A quiet square that holds a row's type icon, or a symbol's letters. */
export function Tile(props: TileProps) {
  const size = props.size ?? "default";
  return (
    <span className={styles.root} data-size={size} aria-hidden="true">
      {"icon" in props ? (
        <Icon name={props.icon} size="icon-small" />
      ) : (
        <span className={styles.text}>{props.text}</span>
      )}
    </span>
  );
}
