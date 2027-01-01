// @vitest-environment node
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";
import * as index from "./index";
import { icons } from "./internal/icons";
import { schemaOf } from "./internal/plugin-spec";
import { pluginSpecs } from "./plugin-specs";

test("sdk/ui/components.json is up to date", () => {
  const path = join(import.meta.dirname, "../../../sdk/ui/components.json");
  const written = readFileSync(path, "utf8");
  const generated = schemaOf(Object.values(pluginSpecs), Object.keys(icons));
  expect(
    generated,
    "sdk/ui/components.json is stale: run make components",
  ).toBe(written);
});

test("every plugin component is exported from index", () => {
  for (const spec of Object.values(pluginSpecs)) {
    if (spec.component === "AccountField") {
      continue;
    }
    if (spec.component === "PortfolioField") {
      continue;
    }
    expect(spec.component in index).toBe(true);
  }
});
