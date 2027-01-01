import { expect, test } from "vitest";
import { match } from "./router";

test.each([
  ["/", "/", {}],
  ["/settings", "/settings", {}],
  ["/settings", "/settings/", {}],
  ["/accounts/:id", "/accounts/42", { id: "42" }],
  ["/accounts/:id", "/accounts/a%20b", { id: "a b" }],
  ["/accounts/:id/lots/:lot", "/accounts/1/lots/2", { id: "1", lot: "2" }],
  ["/", "/settings", null],
  ["/settings", "/", null],
  ["/settings", "/settings/more", null],
  ["/accounts/:id", "/accounts", null],
  ["/accounts/:id", "/accounts/", null],
  ["/accounts/:id", "/accounts/%E0", null],
])("%s against %s", (pattern, path, want) => {
  expect(match(pattern, path)).toEqual(want);
});
