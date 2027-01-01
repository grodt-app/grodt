import { readdirSync, readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { expect, test } from "vitest";
import { type ViolationKind, violations } from "./piggybank.guard";

/** One line of source, whether it is TSX, and the kinds of violation it must have, in order. */
const cases: [
  name: string,
  source: string,
  tsx: boolean,
  kinds: ViolationKind[],
][] = [
  ["a lowercase JSX tag", "<div>", true, ["element"]],
  ["a mixed-case JSX tag", "<myButton />", true, ["element"]],
  [
    "a lowercase JSX tag after a return",
    "return <span>x</span>",
    true,
    ["element"],
  ],
  ["a lowercase JSX tag at a line's end", "<div\n", true, ["element"]],
  ["a self-closing lowercase JSX tag", "<br />", true, ["element"]],
  ["a lowercase custom element", "<my-widget />", true, ["element"]],
  ["a lowercase component through a member", "<motion.div>", true, ["element"]],
  ["a tag in a multi-line template", "`<div>\nstill`", true, []],
  ["a tag in a tagged template", "tag`<div>`", true, []],
  ["a tag in a template expression", "`${<div/>}`", true, ["element"]],
  ["a type argument", 'const [a] = useState<string>("")', true, []],
  ["a less-than comparison", "if (a < b)", true, []],
  ["a comparison without spaces", "if (i<n)", true, []],
  ["an uppercase component", '<Stack gap="md">', true, []],
  ["a fragment", "<>", true, []],
  ["an element in a line comment", "// a <div> here", true, []],
  ["an element in a doc comment", "* <p> in a doc comment", true, []],
  ["a lowercase JSX tag outside TSX", "<div>", false, []],
  ["a className", 'className="x"', false, ["className"]],
  ["an inline style", "style={{ left: 1 }}", false, ["style"]],
  ["a CSS import", 'import "./styles.css";', false, ["css-import"]],
  [
    "a CSS Modules import",
    'import s from "./a.module.css";',
    false,
    ["css-import"],
  ],
  [
    "a relative path into PiggyBank",
    'import { X } from "../piggybank/src/x";',
    false,
    ["piggybank-path"],
  ],
  [
    "a deep import into PiggyBank",
    'import { X } from "@grodt/piggybank/src/x";',
    false,
    ["piggybank-path"],
  ],
  [
    "the PiggyBank entry point",
    'import { X } from "@grodt/piggybank";',
    false,
    [],
  ],
];

for (const [name, source, tsx, kinds] of cases) {
  test(`${name} gives ${kinds.length === 0 ? "no violation" : kinds.join(", ")}`, () => {
    expect(violations(source, tsx).map((violation) => violation.kind)).toEqual(
      kinds,
    );
  });
}

test("lines count from 1 and text is the trimmed line", () => {
  expect(violations("const a = 1;\n\treturn <div>x</div>;", true)).toEqual([
    { line: 2, kind: "element", text: "return <div>x</div>;" },
  ]);
});

/** Every scanned source under web/src: paths relative to it, `/`-separated, sorted. */
function sources(folder = import.meta.dirname): string[] {
  const found: string[] = [];
  for (const entry of readdirSync(folder, { withFileTypes: true })) {
    const full = join(folder, entry.name);
    if (entry.isDirectory()) {
      found.push(...sources(full));
    } else if (
      (entry.name.endsWith(".ts") || entry.name.endsWith(".tsx")) &&
      !entry.name.endsWith(".test.ts") &&
      !entry.name.endsWith(".test.tsx") &&
      entry.name !== "piggybank.guard.ts"
    ) {
      found.push(
        relative(import.meta.dirname, full)
          .split(sep)
          .join("/"),
      );
    }
  }
  return found.sort();
}

/** The violations of a scanned source, given its path relative to web/src. */
function found(path: string) {
  const source = readFileSync(join(import.meta.dirname, path), "utf8");
  return violations(source, path.endsWith(".tsx"));
}

test("every file under web/src has no violation", () => {
  const problems: string[] = [];
  for (const path of sources()) {
    for (const violation of found(path)) {
      problems.push(
        `${path}:${violation.line} ${violation.kind}: ${violation.text}`,
      );
    }
  }
  if (problems.length > 0) {
    throw new Error(
      `${problems.join("\n")}\nUse a PiggyBank component instead (web/piggybank/README.md).`,
    );
  }
});
