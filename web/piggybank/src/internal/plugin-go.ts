import type { PluginSpec, PropSpec } from "./plugin-spec";

/** A plugin node, as `PluginSpec.example.node`. */
export type GoNode = { type: string; props: Record<string, unknown> };

type Specs = Record<string, PluginSpec> | PluginSpec[];

const specOf = (specs: Specs, type: string): PluginSpec | undefined =>
  Array.isArray(specs) ? specs.find((s) => s.component === type) : specs[type];

/** The Go field name of a prop: its name with the first letter upper-cased. */
const goField = (prop: string) => prop.charAt(0).toUpperCase() + prop.slice(1);

/** The Go item type of a prop: the component and the prop's Go name, a trailing "s" removed. */
const itemType = (component: string, prop: string) => {
  const name = goField(prop);
  return component + (name.endsWith("s") ? name.slice(0, -1) : name);
};

/** Whether v is a node. */
const isNode = (v: unknown): v is GoNode =>
  v !== null &&
  typeof v === "object" &&
  !Array.isArray(v) &&
  typeof (v as { type?: unknown }).type === "string";

/** The texts of a words value's parts. */
const wordsTexts = (value: unknown): string[] => {
  if (typeof value === "string") return [value];
  if (!Array.isArray(value)) return [];
  return value.map((part) => {
    if (typeof part === "string") return part;
    if (part !== null && typeof part === "object" && "text" in part) {
      const text = (part as { text?: unknown }).text;
      return typeof text === "string" ? text : "";
    }
    return "";
  });
};

/** A struct literal: one field per line when it has more than one field (or a field breaks over lines), else inline. */
function structLiteral(
  typeName: string,
  entries: [string, string][],
  depth: number,
): string {
  if (entries.length === 0) return `${typeName}{}`;
  if (entries.length === 1 && !entries[0][1].includes("\n")) {
    return `${typeName}{${entries[0][0]}: ${entries[0][1]}}`;
  }
  const lines = entries.map(
    ([name, value]) => `${"\t".repeat(depth + 1)}${name}: ${value},`,
  );
  return `${typeName}{\n${lines.join("\n")}\n${"\t".repeat(depth)}}`;
}

/** A slice literal, formatted as a struct literal. */
function sliceLiteral(
  prefix: string,
  elements: string[],
  depth: number,
): string {
  if (elements.length === 0) return `${prefix}{}`;
  if (elements.length === 1 && !elements[0].includes("\n")) {
    return `${prefix}{${elements[0]}}`;
  }
  const lines = elements.map((e) => `${"\t".repeat(depth + 1)}${e},`);
  return `${prefix}{\n${lines.join("\n")}\n${"\t".repeat(depth)}}`;
}

/** A target as the Go builders build it. */
function targetOf(value: unknown): string {
  if (value === null || typeof value !== "object") return "sdk.Target{}";
  const t = value as Record<string, unknown>;
  const params =
    t.params !== null && typeof t.params === "object"
      ? (t.params as Record<string, unknown>)
      : {};
  const keys = Object.keys(params).sort();
  const paramsGo =
    keys.length === 0
      ? "nil"
      : `map[string]string{${keys.map((k) => `${JSON.stringify(k)}: ${JSON.stringify(String(params[k]))}`).join(", ")}}`;
  if (typeof t.view === "string") {
    return `sdk.ViewTarget(${JSON.stringify(t.view)}, ${paramsGo})`;
  }
  if (typeof t.action === "string") {
    return `sdk.ActionTarget(${JSON.stringify(t.action)}, ${paramsGo})`;
  }
  return "sdk.Target{}";
}

/** Options as Go builds them: each `{Value: "a", Label: "A"}` on one line. */
function optionsOf(value: unknown): string {
  if (!Array.isArray(value)) return "[]sdk.Option{}";
  const options = value.map((o) => {
    const r =
      o !== null && typeof o === "object" ? (o as Record<string, unknown>) : {};
    const label =
      typeof r.label === "string"
        ? r.label
        : Array.isArray(r.label)
          ? wordsTexts(r.label).join("")
          : r.label == null
            ? ""
            : String(r.label);
    const optionValue =
      typeof r.value === "string" ? r.value : String(r.value ?? "");
    return `{Value: ${JSON.stringify(optionValue)}, Label: ${JSON.stringify(label)}}`;
  });
  return `[]sdk.Option{${options.join(", ")}}`;
}

/** A value with no spec, read from its shape: words, a node or nodes, or as it stands. */
function inferredOf(value: unknown, specs: Specs, depth: number): string {
  if (typeof value === "string") return JSON.stringify(value);
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  if (Array.isArray(value)) {
    if (value.every(isNode)) {
      return sliceLiteral(
        "[]sdk.Element",
        value.map((n) => nodeOf(n, specs, depth + 1)),
        depth,
      );
    }
    return wordsOf(value);
  }
  if (isNode(value)) return nodeOf(value, specs, depth);
  return JSON.stringify(value) ?? "nil";
}

/** Words as Go builds them: one text part `sdk.W`, several `sdk.Words{…}`. */
function wordsOf(value: unknown): string {
  const texts = wordsTexts(value);
  if (texts.length === 1) return `sdk.W(${JSON.stringify(texts[0])})`;
  if (texts.length === 0) return "sdk.Words{}";
  return `sdk.Words{${texts.map((t) => `sdk.TextValue(${JSON.stringify(t)})`).join(", ")}}`;
}

/** An item object's fields, in its shape's order. */
function fieldsOf(
  shape: Record<string, PropSpec>,
  component: string,
  prop: string,
  value: unknown,
  specs: Specs,
  depth: number,
): [string, string][] {
  if (value === null || typeof value !== "object" || Array.isArray(value)) {
    return [];
  }
  const obj = value as Record<string, unknown>;
  const entries: [string, string][] = [];
  for (const [name, ps] of Object.entries(shape)) {
    if (obj[name] === undefined) continue;
    entries.push([
      goField(name),
      goValue(ps, obj[name], component, prop, specs, depth),
    ]);
  }
  return entries;
}

/** A prop's value as Go builds it, by its kind. */
function goValue(
  ps: PropSpec,
  value: unknown,
  component: string,
  prop: string,
  specs: Specs,
  depth: number,
): string {
  switch (ps.kind) {
    case "words":
      return wordsOf(value);
    case "string":
    case "icon":
      return JSON.stringify(typeof value === "string" ? value : String(value));
    case "enum":
      return typeof value === "number"
        ? String(value)
        : JSON.stringify(String(value));
    case "number":
      return String(value);
    case "bool":
      if (ps.default === true) {
        return `sdk.Ptr(${value === true ? "true" : "false"})`;
      }
      return value === true ? "true" : "false";
    case "node":
      return isNode(value) ? nodeOf(value, specs, depth) : "nil";
    case "nodes":
      return Array.isArray(value)
        ? sliceLiteral(
            "[]sdk.Element",
            value.filter(isNode).map((n) => nodeOf(n, specs, depth + 1)),
            depth,
          )
        : "[]sdk.Element{}";
    case "target":
      return targetOf(value);
    case "options":
      return optionsOf(value);
    case "item":
      return structLiteral(
        `&sdk.${itemType(component, prop)}`,
        fieldsOf(ps.shape, component, prop, value, specs, depth + 1),
        depth,
      );
    case "items":
      return Array.isArray(value)
        ? sliceLiteral(
            `[]sdk.${itemType(component, prop)}`,
            value.map((item) =>
              structLiteral(
                "",
                fieldsOf(ps.shape, component, prop, item, specs, depth + 2),
                depth + 1,
              ),
            ),
            depth,
          )
        : `[]sdk.${itemType(component, prop)}{}`;
    default:
      return inferredOf(value, specs, depth);
  }
}

/** A node's Go, with the typed builders: its props in the spec's order. */
function nodeOf(node: GoNode, specs: Specs, depth: number): string {
  const props = node.props ?? {};
  const spec = specOf(specs, node.type);
  const entries: [string, string][] = [];
  if (spec) {
    for (const [name, ps] of Object.entries(spec.props)) {
      if (props[name] === undefined) continue;
      entries.push([
        goField(name),
        goValue(ps, props[name], node.type, name, specs, depth + 1),
      ]);
    }
  }
  for (const name of Object.keys(props)) {
    if (spec && name in spec.props) continue;
    if (props[name] === undefined) continue;
    entries.push([goField(name), inferredOf(props[name], specs, depth + 1)]);
  }
  return structLiteral(`sdk.${node.type}`, entries, depth);
}

/** The Go source building node with the typed builders, gofmt-like with tabs. */
export function goOf(node: GoNode, specs: Specs): string {
  return nodeOf(node, specs, 0);
}
