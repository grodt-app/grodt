import { expect, test } from "vitest";
import { sameScreenButRange, screenQuery, screenUrl } from "./queries";

test("a screen's URL is its path under the screens' API, with its params as the query", () => {
  const cases: [string, Record<string, string>, string][] = [
    ["wealth", {}, "/api/v1/screens/wealth"],
    ["wealth", { range: "1M" }, "/api/v1/screens/wealth?range=1M"],
    [
      "holding/h1",
      { accountId: "a 1", range: "ALL" },
      "/api/v1/screens/holding/h1?accountId=a+1&range=ALL",
    ],
  ];
  for (const [path, params, want] of cases)
    expect(screenUrl(path, params)).toEqual(want);
  expect(screenUrl("wealth")).toEqual("/api/v1/screens/wealth");
});

test("two screens' keys differ only in their range, and not otherwise", () => {
  const cases: [readonly unknown[], readonly unknown[], boolean][] = [
    [
      ["screens", "account/x", { range: "1M" }],
      ["screens", "account/x", { range: "ALL" }],
      true,
    ],
    [
      ["screens", "account/x", { range: "1M" }],
      ["screens", "account/y", { range: "ALL" }],
      false,
    ],
    [
      ["screens", "holding/h1", { accountId: "a", range: "1M" }],
      ["screens", "holding/h1", { accountId: "b", range: "1M" }],
      false,
    ],
    [["accounts"], ["accounts"], false],
  ];
  for (const [a, b, want] of cases) expect(sameScreenButRange(a, b)).toBe(want);
});

test("a screen's query key is its path and params under screens", () => {
  expect(screenQuery("account/x", { range: "1M" }).queryKey).toEqual([
    "screens",
    "account/x",
    { range: "1M" },
  ]);
});
