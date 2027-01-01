import { Text } from "../Text/Text";
import styles from "./BulletList.module.css";

export type BulletListProps = {
  items: string[];
};

/** A short list of lines, each behind a bullet, for a sheet's points. */
export function BulletList({ items }: BulletListProps) {
  return (
    <ul className={styles.root}>
      {items.map((item) => (
        <li className={styles.item} key={item}>
          <Text inline>{item}</Text>
        </li>
      ))}
    </ul>
  );
}
