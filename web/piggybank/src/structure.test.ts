import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";

const root = import.meta.dirname;
const components = join(root, "components");

/** The name of each component's folder; none until the first component is written. */
function names(): string[] {
  if (!existsSync(components)) return [];
  return readdirSync(components, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort();
}

test("every component has its files, its README row and its export", () => {
  const readme = readFileSync(join(root, "..", "README.md"), "utf8");
  const index = readFileSync(join(root, "index.ts"), "utf8");
  const problems: string[] = [];
  for (const name of names()) {
    for (const file of [
      `${name}.tsx`,
      `${name}.test.tsx`,
      `${name}.examples.tsx`,
    ]) {
      if (!existsSync(join(components, name, file))) {
        problems.push(`${name}: missing ${file}`);
      }
    }
    const row = `| \`${name}\` |`;
    if (!readme.split("\n").some((line) => line.startsWith(row))) {
      problems.push(`${name}: no row in README.md`);
    }
    if (!index.includes(`./components/${name}/${name}`)) {
      problems.push(`${name}: src/index.ts does not export it`);
    }
  }
  expect(problems).toEqual([]);
});

/** Every CSS file below a folder, at any depth. */
function cssFiles(folder: string): string[] {
  return readdirSync(folder, { recursive: true, encoding: "utf8" })
    .filter((file) => file.endsWith(".css"))
    .map((file) => join(folder, file));
}

test("every stylesheet fixes PiggyBank's layer order first", () => {
  const order = "@layer pb.reset, pb.tokens, pb.components;";
  const problems: string[] = [];
  const files = [...cssFiles(root), ...cssFiles(join(root, "..", "catalogue"))];
  for (const file of files) {
    // The tokens' stylesheet is generated and already opens with the line.
    if (file.endsWith(join("tokens", "tokens.css"))) continue;
    const first = readFileSync(file, "utf8").split("\n")[0];
    if (first !== order) problems.push(`${file}: starts with "${first}"`);
  }
  expect(
    problems,
    "a layer's order is fixed by the first stylesheet that names it: every file declares it, so a component module that loads before tokens.css cannot rank below the reset",
  ).toEqual([]);
});

test("no stylesheet draws a hover state", () => {
  const problems: string[] = [];
  const files = [...cssFiles(root), ...cssFiles(join(root, "..", "catalogue"))];
  for (const file of files) {
    for (const line of readFileSync(file, "utf8").split("\n")) {
      if (!line.includes(":hover")) continue;
      if (line.includes(".collapseWrap:hover .collapseTip")) continue;
      problems.push(`${file}: ${line.trim()}`);
    }
  }
  expect(problems).toEqual([]);
});

test("a tap draws no flash", () => {
  const css = readFileSync(join(root, "global.css"), "utf8");
  expect(css).toContain("-webkit-tap-highlight-color: transparent");
});

/** The class selectors a module defines, without comments or the at-rule's layer names. */
function classes(css: string): string[] {
  const source = css
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/@layer[^{;]*[;{]/g, "");
  const found = new Set<string>();
  for (const match of source.matchAll(/\.([A-Za-z_][\w-]*)/g)) {
    found.add(match[1]);
  }
  return [...found].sort();
}

/** Whether a source mentions a class through styles, as styles.name or styles["name"]. */
function uses(source: string, name: string): boolean {
  return (
    new RegExp(`\\bstyles\\.${name}\\b`).test(source) ||
    new RegExp(`\\bstyles\\[["']${name}["']\\]`).test(source)
  );
}

test("every class a module defines is used by its component", () => {
  const problems: string[] = [];
  for (const name of names()) {
    const folder = join(components, name);
    const sources = readdirSync(folder)
      .filter((file) => file.endsWith(".tsx"))
      .map((file) => readFileSync(join(folder, file), "utf8"));
    for (const file of readdirSync(folder).filter((f) =>
      f.endsWith(".module.css"),
    )) {
      for (const cssClass of classes(
        readFileSync(join(folder, file), "utf8"),
      )) {
        if (!sources.some((source) => uses(source, cssClass))) {
          problems.push(
            `${name}/${file}: .${cssClass} is not used through styles.${cssClass}`,
          );
        }
      }
    }
  }
  expect(problems).toEqual([]);
});
