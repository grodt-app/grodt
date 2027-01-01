import { type ReactNode, useId } from "react";
import { Icon } from "../Icon/Icon";
import styles from "./ChoiceList.module.css";

export type Choice = {
  id: string;
  title: string;
  detail?: string;
  /** The detail is the row's description for a screen reader, not part of its name. */
  described?: boolean;
  avatar?: ReactNode;
  /** The row's name for a screen reader, when its title and detail are more than the caller wants it named. */
  label?: string;
  onPress: () => void;
};

export type ChoiceListProps = {
  choices: Choice[];
};

/** A group card of what can be made, each row a chooser that ends in a chevron. */
export function ChoiceList({ choices }: ChoiceListProps) {
  const base = useId();
  return (
    <ul className={styles.root}>
      {choices.map((choice) => {
        const detailId = `${base}-${choice.id}-detail`;
        const describedBy =
          choice.described && choice.detail !== undefined
            ? detailId
            : undefined;
        return (
          <li key={choice.id}>
            <button
              className={styles.row}
              type="button"
              aria-label={choice.label}
              aria-describedby={describedBy}
              onClick={choice.onPress}
            >
              {choice.avatar}
              <span className={styles.text}>
                <span className={styles.title}>{choice.title}</span>
                {choice.detail !== undefined && (
                  <span
                    className={styles.detail}
                    id={choice.described ? detailId : undefined}
                  >
                    {choice.detail}
                  </span>
                )}
              </span>
              <span className={styles.chevron}>
                <Icon name="chevron-right" size="tick" />
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
