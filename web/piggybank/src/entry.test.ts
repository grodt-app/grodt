// @vitest-environment node
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";

test("the entry loads the tokens, then the global styles", () => {
  const source = readFileSync(join(import.meta.dirname, "index.ts"), "utf8");
  const lines = source.split("\n");
  expect(
    lines[0],
    "the app loads PiggyBank's CSS only through these imports",
  ).toBe('import "./tokens/tokens.css";');
  expect(
    lines[1],
    "the app loads PiggyBank's CSS only through these imports",
  ).toBe('import "./global.css";');
});
