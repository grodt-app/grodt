// Days are YYYY-MM-DD strings and months 1-12; all arithmetic is in UTC, so a day is the same day everywhere.

const utcDay = (day: string) => new Date(`${day}T00:00:00Z`);

/** The day n days after day, such as "2026-03-01" one day before a leap day's February. */
export function addDays(day: string, n: number): string {
  const d = utcDay(day);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** The day n months after day, its day number clamped to the target month's length. */
export function addMonths(day: string, n: number): string {
  const d = utcDay(day);
  const index = d.getUTCFullYear() * 12 + d.getUTCMonth() + n;
  const year = Math.floor(index / 12);
  const month = index % 12;
  const clamped = Math.min(d.getUTCDate(), daysInMonth(year, month + 1));
  return new Date(Date.UTC(year, month, clamped)).toISOString().slice(0, 10);
}

/** How many days month of year has, a leap February included. */
export function daysInMonth(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

/**
 * The empty cells before the 1st of month of year, when the week starts on firstDay (1 is Monday, 7 is Sunday).
 */
export function leadingBlanks(
  year: number,
  month: number,
  firstDay: number,
): number {
  const weekday = new Date(Date.UTC(year, month - 1, 1)).getUTCDay();
  const iso = weekday === 0 ? 7 : weekday;
  return (iso - firstDay + 7) % 7;
}

/** The locale's own week info, which older and newer engines name differently. */
type WeekInfoLocale = Intl.Locale & {
  getWeekInfo?: () => { firstDay?: number };
  weekInfo?: { firstDay?: number };
};

/** The day a week starts on in locale: 1 (Monday) to 7 (Sunday), and Monday when it does not say. */
export function firstDayOfWeek(locale: string): number {
  try {
    const l = new Intl.Locale(locale) as WeekInfoLocale;
    return l.getWeekInfo?.().firstDay ?? l.weekInfo?.firstDay ?? 1;
  } catch {
    return 1;
  }
}

/** The seven weekday names in locale, narrow or long, from firstDay on. */
export function weekdayNames(
  locale: string,
  firstDay: number,
  width: "narrow" | "long" = "narrow",
): string[] {
  const format = new Intl.DateTimeFormat(locale, {
    weekday: width,
    timeZone: "UTC",
  });
  // 1 January 2024 was a Monday, so day k (1-7) of that week is Date.UTC(2024, 0, k).
  return Array.from({ length: 7 }, (_, i) => {
    const k = ((firstDay - 1 + i) % 7) + 1;
    return format.format(new Date(Date.UTC(2024, 0, k)));
  });
}

/** The pill's label for day: today or yesterday in the caller's words, and otherwise its date. */
export function dayLabel(
  day: string,
  today: string,
  locale: string,
  todayLabel: string,
  yesterdayLabel: string,
): string {
  if (day === today) return todayLabel;
  if (day === addDays(today, -1)) return yesterdayLabel;
  return new Intl.DateTimeFormat(locale, {
    weekday: "short",
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  }).format(utcDay(day));
}

/** The full name of day, such as "Monday, 30 November 2026", for a day button's label. */
export function fullDayLabel(day: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    dateStyle: "full",
    timeZone: "UTC",
  }).format(utcDay(day));
}

/** The title of a calendar showing month of year, such as "November 2026". */
export function monthTitle(
  year: number,
  month: number,
  locale: string,
): string {
  return new Intl.DateTimeFormat(locale, {
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(Date.UTC(year, month - 1, 1)));
}

/** The day a calendar key moves to, or null for another key. */
export function movedDay(day: string, key: string): string | null {
  switch (key) {
    case "ArrowLeft":
      return addDays(day, -1);
    case "ArrowRight":
      return addDays(day, 1);
    case "ArrowUp":
      return addDays(day, -7);
    case "ArrowDown":
      return addDays(day, 7);
    case "PageUp":
      return addMonths(day, -1);
    case "PageDown":
      return addMonths(day, 1);
    default:
      return null;
  }
}

/** day itself, or max when day is later: the last day a calendar may choose. */
export function cappedTo(day: string, max: string): string {
  return day > max ? max : day;
}
