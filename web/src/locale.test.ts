import { expect, test } from "vitest";
import { closestLocale } from "./locale";

test("the browser's languages pick the closest supported format, as Accept-Language does on the server", () => {
  expect(closestLocale(["hu-HU", "hu", "en-US"])).toBe("hu-HU");
  expect(closestLocale(["hu"])).toBe("hu-HU");
  expect(closestLocale(["en-us"])).toBe("en-US");
  expect(closestLocale(["en"])).toBe("en-GB");
  expect(closestLocale(["en-AU", "en"])).toBe("en-GB");
  expect(closestLocale(["de-AT"])).toBe("de-DE");
  expect(closestLocale(["ja-JP", "de"])).toBe("de-DE");
  expect(closestLocale(["ja-JP"])).toBe("en-GB");
  expect(closestLocale([])).toBe("en-GB");
});
