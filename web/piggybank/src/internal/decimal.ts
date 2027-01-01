/** The decimal and group separators of locale's numbers, such as "," and "." in de-DE. */
const separators = (locale: string) => {
  const part = (n: number, type: string) =>
    new Intl.NumberFormat(locale).formatToParts(n).find((p) => p.type === type)
      ?.value ?? "";
  return { decimal: part(1.5, "decimal"), group: part(12345, "group") };
};

/** d, an exact decimal string, as the user types it in locale's number format: its decimal separator, no groups. */
export const decimalText = (d: string, locale: string) =>
  d.replace(".", separators(locale).decimal);

/** An example of a decimal in locale's number format, such as "12,50" in de-DE. */
export const decimalExample = (locale: string) => decimalText("12.50", locale);

/**
 * The value of an HTML pattern attribute for a decimal in locale's number format: exactly the texts a reader takes
 * as a decimal of zero or more with at most decimals decimals, such as "1,234.5" in en-GB, and nothing else. No sign.
 */
export function decimalPattern(locale: string, decimals: number): string {
  const { decimal, group } = separators(locale);
  // A reader leaves out whitespace anywhere, so each digit and separator may be followed by any.
  const space = "\\s*";
  const digit = `[0-9]${space}`;
  const digits = `(?:${digit})+`;
  const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const at = (s: string) => `${esc(s)}${space}`;
  const fraction = `(?:${digit}){1,${decimals}}`;
  // A group separator that is a point or a comma groups the whole part in threes.
  const whole = /[.,]/.test(group)
    ? `(?:(?:${digit}){1,3}(?:${at(group)}(?:${digit}){3})+|${digits})`
    : digits;
  const number = (mark: string) =>
    `(?:${whole}(?:${at(mark)}${fraction})?|${at(mark)}${fraction})`;
  // Where the decimal is a comma and groups are spaces, a point is a decimal point too.
  const marks =
    decimal === "," && !/[.,]/.test(group) ? [decimal, "."] : [decimal];
  return `${space}(?:${marks.map(number).join("|")})`;
}
