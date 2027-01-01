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

/**
 * The time zones to choose from, with current first when the browser's list lacks it, such as "UTC" in some browsers.
 */
export function timeZones(current: string): string[] {
  const zones = Intl.supportedValuesOf("timeZone");
  if (!zones.includes(current)) zones.unshift(current);
  return zones;
}
