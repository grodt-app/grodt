import { type KeyboardEvent, useEffect, useId, useRef, useState } from "react";
import {
  addMonths,
  cappedTo,
  dayLabel,
  daysInMonth,
  firstDayOfWeek,
  fullDayLabel,
  leadingBlanks,
  monthTitle,
  movedDay,
  weekdayNames,
} from "#internal/calendar";
import { Icon } from "../Icon/Icon";
import styles from "./DateField.module.css";

const pad = (n: number, width = 2) => String(n).padStart(width, "0");

/** The day's month, as a year and a month of 1-12. */
const monthOf = (day: string) => ({
  year: Number(day.slice(0, 4)),
  month: Number(day.slice(5, 7)),
});

export type DateFieldProps = {
  name: string;
  label: string;
  defaultValue: string;
  value?: string;
  today: string;
  max?: string;
  locale: string;
  error?: string;
  required?: boolean;
  /** The pill's text while no day is chosen; without it an empty pill shows nothing. */
  emptyLabel?: string;
  onChange?: (day: string) => void;
  previousMonthLabel: string;
  nextMonthLabel: string;
  todayLabel: string;
  yesterdayLabel: string;
};

/**
 * A date field: its label and the day as a pill, which opens a month calendar under it. A day a tap picks, or the
 * arrows, the page keys and Escape move through, and the keyboard's way out keeps the sheet open. A day after max
 * cannot be chosen; without max, no day is refused. With value and onChange it is controlled, as AmountField;
 * without value it keeps its own from defaultValue. onChange is called with the day a pick changes it to. It has no
 * bottom margin, and draws a hairline under itself when another row follows it, so it sits in a group like a row.
 */
export function DateField({
  name,
  label,
  defaultValue,
  value: controlledValue,
  today,
  max,
  locale,
  error,
  required = false,
  emptyLabel,
  onChange,
  previousMonthLabel,
  nextMonthLabel,
  todayLabel,
  yesterdayLabel,
}: DateFieldProps) {
  const [ownValue, setOwnValue] = useState(defaultValue);
  const controlled = controlledValue !== undefined;
  const value = controlled ? controlledValue : ownValue;
  // With no day chosen the calendar opens on today, or on max when max is earlier.
  const opening = max !== undefined && max < today ? max : today;
  const [open, setOpen] = useState(false);
  // The focusable day, whose month the calendar shows.
  const [focusDay, setFocusDay] = useState(value === "" ? opening : value);
  const pill = useRef<HTMLButtonElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const mounted = useRef(false);
  const days = useRef(new Map<string, HTMLButtonElement>());
  const focusPending = useRef(false);
  const base = useId();
  const labelId = `${base}-label`;
  const pillId = `${base}-pill`;
  const calendarId = `${base}-calendar`;
  const titleId = `${base}-title`;
  const errorId = `${base}-error`;

  // A day moved to by the keyboard gets focus once it is rendered.
  useEffect(() => {
    if (!focusPending.current) return;
    focusPending.current = false;
    days.current.get(focusDay)?.focus();
  }, [focusDay]);

  // A new value tells the form that something changed, so that Save compares again.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the effect runs on each new value
  useEffect(() => {
    if (!mounted.current) {
      mounted.current = true;
      return;
    }
    field.current?.dispatchEvent(new Event("change", { bubbles: true }));
  }, [value]);

  const toggle = () => {
    if (open) {
      setOpen(false);
      return;
    }
    setFocusDay(value === "" ? opening : value);
    setOpen(true);
  };

  const pick = (day: string) => {
    if (day !== value) {
      if (!controlled) setOwnValue(day);
      onChange?.(day);
    }
    setOpen(false);
    pill.current?.focus();
  };

  const move = (e: KeyboardEvent<HTMLButtonElement>, day: string) => {
    const target = movedDay(day, e.key);
    if (target === null) return;
    e.preventDefault();
    if (max !== undefined && target > max) return;
    focusPending.current = true;
    setFocusDay(target);
  };

  // The keyboard's way out closes the calendar and keeps the sheet open.
  const onEscape = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    setOpen(false);
    pill.current?.focus();
  };

  const { year, month } = monthOf(focusDay);
  const first = firstDayOfWeek(locale);
  const count = daysInMonth(year, month);
  const blanks = leadingBlanks(year, month, first);
  const nextFirst = addMonths(`${pad(year, 4)}-${pad(month)}-01`, 1);

  return (
    <div className={styles.root}>
      <div className={styles.row}>
        <span className={styles.label} id={labelId}>
          {label}
        </span>
        <button
          ref={pill}
          type="button"
          className={
            value === "" ? `${styles.pill} ${styles.empty}` : styles.pill
          }
          id={pillId}
          aria-expanded={open}
          aria-controls={calendarId}
          aria-labelledby={`${labelId} ${pillId}`}
          aria-describedby={error ? errorId : undefined}
          onClick={toggle}
          onKeyDown={open ? onEscape : undefined}
        >
          {value === ""
            ? emptyLabel
            : dayLabel(value, today, locale, todayLabel, yesterdayLabel)}
        </button>
        <input
          ref={field}
          type="text"
          className={styles.value}
          name={name}
          value={value}
          required={required}
          tabIndex={-1}
          aria-hidden="true"
          onChange={() => {}}
          onInvalid={(event) => {
            event.preventDefault();
            pill.current?.focus();
          }}
        />
      </div>
      {open && (
        // biome-ignore lint/a11y/noStaticElementInteractions: Escape from any button in the calendar closes it
        <div className={styles.calendar} id={calendarId} onKeyDown={onEscape}>
          <div className={styles.head}>
            <button
              className={styles.nav}
              type="button"
              aria-label={previousMonthLabel}
              onClick={() => setFocusDay(addMonths(focusDay, -1))}
            >
              <Icon name="chevron-left" size="icon-small" />
            </button>
            <strong className={styles.title} id={titleId} aria-live="polite">
              {monthTitle(year, month, locale)}
            </strong>
            <button
              className={styles.nav}
              type="button"
              aria-label={nextMonthLabel}
              onClick={() =>
                setFocusDay(
                  max === undefined
                    ? addMonths(focusDay, 1)
                    : cappedTo(addMonths(focusDay, 1), max),
                )
              }
              disabled={max !== undefined && nextFirst > max}
            >
              <Icon name="chevron-right" size="icon-small" />
            </button>
          </div>
          {/* biome-ignore lint/a11y/useSemanticElements: the grid is a layout of day buttons, not a fieldset of a form */}
          <div className={styles.grid} role="group" aria-labelledby={titleId}>
            {weekdayNames(locale, first).map((name, i) => (
              <span
                className={styles.weekday}
                aria-hidden="true"
                // biome-ignore lint/suspicious/noArrayIndexKey: a week's cells are positional and fixed
                key={`${name}-${i}`}
              >
                {name}
              </span>
            ))}
            {Array.from({ length: blanks }, (_, i) => (
              <span
                className={styles.out}
                // biome-ignore lint/suspicious/noArrayIndexKey: the blanks are a fixed run of empty cells
                key={`out-${i}`}
              />
            ))}
            {Array.from({ length: count }, (_, i) => {
              const day = `${pad(year, 4)}-${pad(month)}-${pad(i + 1)}`;
              return (
                <button
                  key={day}
                  type="button"
                  className={styles.day}
                  ref={(el) => {
                    if (el) days.current.set(day, el);
                    else days.current.delete(day);
                  }}
                  aria-label={fullDayLabel(day, locale)}
                  aria-pressed={day === value}
                  aria-current={day === today ? "date" : undefined}
                  disabled={max !== undefined && day > max}
                  tabIndex={day === focusDay ? 0 : -1}
                  onClick={() => pick(day)}
                  onKeyDown={(e) => move(e, day)}
                >
                  {Number(day.slice(8))}
                </button>
              );
            })}
          </div>
        </div>
      )}
      {error && (
        <p id={errorId} className={styles.error}>
          {error}
        </p>
      )}
    </div>
  );
}
