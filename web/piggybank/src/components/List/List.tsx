import { type ReactNode, useRef } from "react";
import { useLabels } from "#internal/context";
import { useLinkClick } from "#internal/navigate";
import { Button } from "../Button/Button";
import { Icon } from "../Icon/Icon";
import styles from "./List.module.css";
import { useSlide } from "./slide";

type ListItemBase = {
  id: string;
  title: string;
  /** The row's name for a screen reader, when its title and detail are more than the caller wants it named. */
  label?: string;
  detail?: string;
  badge?: ReactNode;
  value?: ReactNode;
  avatar?: ReactNode;
  note?: string;
  error?: string;
  /** Controls after the row's own, such as two icon buttons that reorder it. */
  actions?: ReactNode;
  /** Let the title and value wrap onto more lines instead of one shortened line each. */
  wrap?: boolean;
  /** The title in the muted tone at body weight, for a caveat line. */
  muted?: boolean;
};

type ListEnd =
  | { to: string; onPress?: never; action?: never }
  | {
      onPress: () => void;
      disabled?: boolean;
      to?: never;
      action?: never;
    }
  | {
      action: {
        label: string;
        onPress: () => void;
        disabled?: boolean;
        accessibleLabel?: string;
      };
      to?: never;
      onPress?: never;
    }
  | { to?: never; onPress?: never; action?: never };

export type ListItem = ListItemBase & ListEnd;

export type ListProps = {
  items: ListItem[];
  tail?: ListItem[];
  /** The id of the row the user just moved, which rises over the others as it slides to its new place. */
  lifted?: string;
} & ({ cap?: never; seeAll?: never } | { cap: number; seeAll: string });

/** One tall row of a card: its avatar, title, detail and value, and the one control at its end. */
function Row({ item }: { item: ListItem }) {
  const onClick = useLinkClick(item.to ?? "");
  const content = (
    <>
      {item.avatar}
      <span className={styles.text}>
        <span className={styles.title}>{item.title}</span>
        {item.detail !== undefined && (
          <span className={styles.detail}>
            <span className={styles.detailText}>{item.detail}</span>
            {item.badge}
          </span>
        )}
        {item.note !== undefined && (
          <span className={styles.note}>{item.note}</span>
        )}
        {item.error !== undefined && (
          <span className={styles.error}>{item.error}</span>
        )}
      </span>
      {item.value !== undefined && (
        <span className={styles.value}>{item.value}</span>
      )}
      {item.action !== undefined && (
        <Button
          variant="secondary"
          label={item.action.accessibleLabel}
          onPress={item.action.onPress}
          disabled={item.action.disabled}
        >
          {item.action.label}
        </Button>
      )}
      {item.actions}
      {(item.to !== undefined || item.onPress !== undefined) && (
        <span className={styles.chevron}>
          <Icon name="chevron-right" size="tick" />
        </span>
      )}
    </>
  );
  if (item.to !== undefined) {
    return (
      <a
        className={styles.row}
        data-wrap={item.wrap}
        data-muted={item.muted}
        href={item.to}
        aria-label={item.label}
        onClick={onClick}
      >
        {content}
      </a>
    );
  }
  if (item.onPress !== undefined) {
    return (
      <button
        className={styles.row}
        data-wrap={item.wrap}
        data-muted={item.muted}
        type="button"
        aria-label={item.label}
        disabled={item.disabled}
        onClick={item.onPress}
      >
        {content}
      </button>
    );
  }
  return (
    <div className={styles.row} data-wrap={item.wrap} data-muted={item.muted}>
      {content}
    </div>
  );
}

/**
 * The tall rows of a section's card, then a tail's rows, capped with a "See all" link after them. When the rows change
 * order, each slides to its new place (slide.ts); lifted rises over the others.
 */
export function List({ items, tail, cap, seeAll, lifted }: ListProps) {
  const { seeAll: seeAllLabel } = useLabels();
  const onClick = useLinkClick(seeAll ?? "");
  const shown = seeAll === undefined ? items : items.slice(0, cap);
  const rows = [...shown, ...(tail ?? [])];
  const list = useRef<HTMLUListElement>(null);
  useSlide(
    list,
    rows.map((item) => item.id),
    lifted,
  );
  return (
    <>
      <ul ref={list} className={styles.list}>
        {rows.map((item) => (
          <li className={styles.item} key={item.id}>
            <Row item={item} />
          </li>
        ))}
      </ul>
      {seeAll !== undefined && (
        <a className={styles.seeAll} href={seeAll} onClick={onClick}>
          {seeAllLabel}
        </a>
      )}
    </>
  );
}
