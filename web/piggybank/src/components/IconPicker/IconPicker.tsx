import { type MouseEvent, useId } from "react";
import type { AvatarIcon } from "#internal/avatar-icons";
import { Avatar } from "../Avatar/Avatar";
import { Icon } from "../Icon/Icon";
import styles from "./IconPicker.module.css";

export type IconPickerChoice = { icon: AvatarIcon; label: string };

export type IconPickerGroup = { label: string; choices: IconPickerChoice[] };

export type IconPickerProps = {
  name: string;
  groups: IconPickerGroup[];
  /** The chosen icon, or null for none. */
  value: AvatarIcon | null;
  onChange: (icon: AvatarIcon | null) => void;
  /** The row that chooses no icon: its name and the line under it. */
  none: { label: string; hint: string };
  /**
   * Called after a choice made with a pointer, such as to leave the picker; a choice made with the arrow keys stays.
   */
  onChoose?: () => void;
};

/**
 * A grid of icons in groups under a row that chooses none. Every icon is a radio of one group, so the arrow keys move
 * between them all and a screen reader names the chosen one; groups say what their icons are.
 */
export function IconPicker({
  name,
  groups,
  value,
  onChange,
  none,
  onChoose,
}: IconPickerProps) {
  const labelId = useId();
  const hintId = useId();
  const choose = (event: MouseEvent<HTMLInputElement>) => {
    if (event.detail > 0) onChoose?.();
  };
  return (
    <>
      <label className={styles.none} data-checked={value === null}>
        <input
          className={styles.radio}
          type="radio"
          name={name}
          value=""
          checked={value === null}
          aria-labelledby={labelId}
          aria-describedby={hintId}
          onChange={() => onChange(null)}
          onClick={choose}
        />
        <Avatar icon={null} />
        <span className={styles.text}>
          <span className={styles.title} id={labelId}>
            {none.label}
          </span>
          <span className={styles.hint} id={hintId}>
            {none.hint}
          </span>
        </span>
        {value === null && (
          <span className={styles.tick}>
            <Icon name="tick" size="tick" />
          </span>
        )}
      </label>
      {groups.map((group) => (
        <fieldset key={group.label} className={styles.group}>
          <legend className={styles.legend}>{group.label}</legend>
          <span className={styles.grid}>
            {group.choices.map((choice) => (
              <label
                key={choice.icon}
                className={styles.choice}
                title={choice.label}
              >
                <input
                  className={styles.radio}
                  type="radio"
                  name={name}
                  value={choice.icon}
                  checked={value === choice.icon}
                  aria-label={choice.label}
                  onChange={() => onChange(choice.icon)}
                  onClick={choose}
                />
                <Avatar icon={choice.icon} size="mini" />
              </label>
            ))}
          </span>
        </fieldset>
      ))}
    </>
  );
}
