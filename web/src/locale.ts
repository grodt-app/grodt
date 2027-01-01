import { locales } from "./api.gen";

/**
 * The supported number and date format that the browser's languages ask for, picked as the server picks from
 * Accept-Language (FromAcceptLanguage in internal/format): the first language that is a supported tag, or failing that,
 * the first supported tag in its language; else en-GB, the Go DefaultLocale.
 */
export function closestLocale(languages: readonly string[]): string {
  const tags = Object.keys(locales);
  for (const language of languages) {
    const lower = language.toLowerCase();
    const base = lower.split("-")[0];
    const tag =
      tags.find((t) => t.toLowerCase() === lower) ??
      tags.find((t) => t.split("-")[0] === base);
    if (tag) return tag;
  }
  return "en-GB";
}
