/**
 * The PiggyBank guard: a file in `web/src` renders only PiggyBank components, so
 * raw markup, class names, inline styles, CSS imports and paths into PiggyBank
 * are violations. `piggybank.guard.test.ts` scans the sources with it.
 *
 * No JSX parser is installed in `web/node_modules` (TypeScript 7 exports no
 * `createSourceFile`, and Vite's toolchain brings no `oxc-parser`), so the
 * source is read as text: the inside of comments and strings is blanked first,
 * then the patterns below run over what is left, which lets a tag span lines.
 */

export type ViolationKind =
  | "element"
  | "className"
  | "style"
  | "css-import"
  | "piggybank-path";

export type Violation = { line: number; kind: ViolationKind; text: string };

/** A lowercase JSX tag, after a character that cannot end a type or a name. */
const ELEMENT = /(?<![A-Za-z0-9_$.])<[a-z][A-Za-z0-9-]*(?=[\s/>.]|$)/g;
const CLASS_NAME = /\bclassName\s*=/g;
const STYLE = /\bstyle\s*=\s*\{/g;
/** A line that names a module: an import, an export from, or a require. */
const MODULE_LINE = /\b(?:import|from|require)\b/;
const SPECIFIER = /["']([^"']+)["']/g;

/**
 * The source with the inside of its comments and strings blanked, so that an
 * offset and a line still fall where they did in the source. A template's
 * literal parts are blanked, but its `${…}` expressions are scanned as code.
 */
function withoutCommentsAndStrings(source: string): string {
  const out = source.split("");
  const blank = (from: number, to: number) => {
    for (let i = from; i < to; i++) {
      if (out[i] !== "\n" && out[i] !== "\r") out[i] = " ";
    }
  };

  /** Blanks a ' or " string, which ends at its quote or at the line's end; returns the index after it. */
  function quoted(i: number, quote: string): number {
    let j = i + 1;
    while (j < source.length && source[j] !== quote) {
      if (source[j] === "\\") j++;
      else if (source[j] === "\n") break;
      j++;
    }
    blank(i + 1, Math.min(j, source.length));
    return j < source.length && source[j] === quote ? j + 1 : j;
  }

  /** Blanks a template's literal parts across newlines, scanning its expressions; returns the index after it. */
  function template(i: number): number {
    let j = i + 1;
    let literal = j;
    while (j < source.length) {
      if (source[j] === "\\") {
        j += 2;
      } else if (source[j] === "`") {
        blank(literal, j);
        return j + 1;
      } else if (source[j] === "$" && source[j + 1] === "{") {
        blank(literal, j);
        j = code(j + 2, true);
        if (j < source.length && source[j] === "}") j++;
        literal = j;
      } else {
        j++;
      }
    }
    blank(literal, source.length);
    return source.length;
  }

  /**
   * Scans code from i, blanking its comments and strings. With stopAtBrace it
   * returns the `}` that closes a template's `${…}` expression instead.
   */
  function code(i: number, stopAtBrace: boolean): number {
    let depth = 0;
    while (i < source.length) {
      if (i === 0 || source[i - 1] === "\n") {
        let j = i;
        while (j < source.length && (source[j] === " " || source[j] === "\t"))
          j++;
        if (source[j] === "*") {
          const end = source.indexOf("\n", j);
          const stop = end === -1 ? source.length : end;
          blank(j, stop);
          i = stop;
          continue;
        }
      }
      const char = source[i];
      if (char === "/" && source[i + 1] === "/") {
        const end = source.indexOf("\n", i);
        const stop = end === -1 ? source.length : end;
        blank(i, stop);
        i = stop;
      } else if (char === "/" && source[i + 1] === "*") {
        const end = source.indexOf("*/", i + 2);
        const stop = end === -1 ? source.length : end + 2;
        blank(i, stop);
        i = stop;
      } else if (char === "`") {
        i = template(i);
      } else if (
        (char === '"' || char === "'") &&
        !/[A-Za-z0-9_$]/.test(source[i - 1] ?? "")
      ) {
        i = quoted(i, char);
      } else if (stopAtBrace && char === "{") {
        depth++;
        i++;
      } else if (stopAtBrace && char === "}") {
        if (depth === 0) return i;
        depth--;
        i++;
      } else {
        i++;
      }
    }
    return i;
  }

  code(0, false);
  return out.join("");
}

/** Every violation in a source, a pure function of it; `tsx` turns on the element rule. */
export function violations(source: string, tsx: boolean): Violation[] {
  const code = withoutCommentsAndStrings(source);
  const lines = source.split("\n");
  const found: Violation[] = [];
  const seen = new Set<string>();
  const at = (line: number, kind: ViolationKind) => {
    const key = `${line}:${kind}`;
    if (seen.has(key)) return;
    seen.add(key);
    found.push({ line, kind, text: (lines[line - 1] ?? "").trim() });
  };
  const lineOf = (index: number) => code.slice(0, index).split("\n").length;
  if (tsx) {
    for (const match of code.matchAll(ELEMENT))
      at(lineOf(match.index), "element");
  }
  for (const match of code.matchAll(CLASS_NAME))
    at(lineOf(match.index), "className");
  for (const match of code.matchAll(STYLE)) at(lineOf(match.index), "style");
  lines.forEach((line, index) => {
    const text = line.trim();
    if (
      text.startsWith("//") ||
      text.startsWith("/*") ||
      text.startsWith("*")
    ) {
      return;
    }
    if (!MODULE_LINE.test(line)) return;
    for (const match of line.matchAll(SPECIFIER)) {
      const specifier = match[1];
      if (specifier.endsWith(".css")) at(index + 1, "css-import");
      if (
        specifier.startsWith("@grodt/piggybank/") ||
        (specifier.startsWith(".") && specifier.includes("piggybank/"))
      ) {
        at(index + 1, "piggybank-path");
      }
    }
  });
  return found.sort((a, b) => a.line - b.line);
}
