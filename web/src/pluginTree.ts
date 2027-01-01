import { type FieldKind, type PropSpec, pluginSpecs } from "@grodt/piggybank";
import type { PluginNode } from "./api.gen";

/** The words' texts joined: each value as the server wrote it, "" for a missing text. */
export function wordsText(v: unknown): string {
  if (typeof v === "string") return v;
  if (!Array.isArray(v)) return "";
  return v
    .map((part) => {
      if (typeof part === "string") return part;
      if (part !== null && typeof part === "object" && "text" in part) {
        const text = (part as { text?: unknown }).text;
        return typeof text === "string" ? text : "";
      }
      return "";
    })
    .join("");
}

/** One field of a view, as the frame types, starts and sends it. */
export type TreeField = {
  name: string;
  kind: FieldKind;
  label: string;
  required: boolean;
  defaultValue: string | null;
  options: [string, string][];
  hint: string | null;
  max: string | null;
};

/** A node's props, {} when the server sent none. */
const propsOf = (node: PluginNode): Record<string, unknown> => node.props ?? {};

/** Whether v is a node. */
const isNode = (v: unknown): v is PluginNode =>
  v !== null &&
  typeof v === "object" &&
  typeof (v as { type?: unknown }).type === "string";

/** The options of a field or choice: each {value, label} as a pair. */
const optionsOf = (v: unknown): [string, string][] => {
  if (!Array.isArray(v)) return [];
  return v.map((o): [string, string] => {
    if (o === null || typeof o !== "object") return ["", ""];
    const r = o as Record<string, unknown>;
    const value =
      typeof r.value === "string"
        ? r.value
        : r.value == null
          ? ""
          : String(r.value);
    const label =
      typeof r.label === "string"
        ? r.label
        : Array.isArray(r.label)
          ? wordsText(r.label)
          : r.label == null
            ? ""
            : String(r.label);
    return [value, label];
  });
};

/** The start of a field: its defaultValue, else its value, else its checked, else none. */
const defaultOf = (props: Record<string, unknown>): string | null => {
  if (typeof props.defaultValue === "string") return props.defaultValue;
  if (typeof props.value === "string") return props.value;
  if (typeof props.checked === "boolean") return String(props.checked);
  return null;
};

/** Calls visit on node, then on every node under it by its spec, in document order. */
function walkNode(node: PluginNode, visit: (node: PluginNode) => void) {
  visit(node);
  const spec = pluginSpecs[node.type];
  if (!spec) return;
  const props = propsOf(node);
  for (const [name, ps] of Object.entries(spec.props)) {
    walkProp(ps, props[name], visit);
  }
}

/** Calls visit on the nodes a prop holds: a node, nodes, or nodes in an item or items by their shape. */
function walkProp(
  ps: PropSpec,
  value: unknown,
  visit: (node: PluginNode) => void,
) {
  switch (ps.kind) {
    case "node":
      if (isNode(value)) walkNode(value, visit);
      break;
    case "nodes":
      if (Array.isArray(value))
        for (const n of value) if (isNode(n)) walkNode(n, visit);
      break;
    case "item":
      walkObject(ps.shape, value, visit);
      break;
    case "items":
      if (Array.isArray(value))
        for (const item of value) walkObject(ps.shape, item, visit);
      break;
    default:
      break;
  }
}

/** Calls visit on the nodes an item object holds by its shape. */
function walkObject(
  shape: Record<string, PropSpec>,
  value: unknown,
  visit: (node: PluginNode) => void,
) {
  if (value === null || typeof value !== "object" || Array.isArray(value))
    return;
  const obj = value as Record<string, unknown>;
  for (const [name, ps] of Object.entries(shape)) {
    walkProp(ps, obj[name], visit);
  }
}

/** Every field of the nodes, at any depth, in document order; an unknown type is skipped. */
export function fieldsOf(nodes: PluginNode[]): TreeField[] {
  const out: TreeField[] = [];
  const visit = (node: PluginNode) => {
    const spec = pluginSpecs[node.type];
    if (!spec?.field) return;
    const props = propsOf(node);
    out.push({
      name: typeof props.name === "string" ? props.name : "",
      kind: spec.field,
      label:
        props.label !== undefined
          ? wordsText(props.label)
          : wordsText(props.legend),
      required: props.required === true,
      defaultValue: defaultOf(props),
      options: optionsOf(props.options),
      hint: props.hint !== undefined ? wordsText(props.hint) : null,
      max: typeof props.max === "string" ? props.max : null,
    });
  };
  for (const node of nodes ?? []) walkNode(node, visit);
  return out;
}

/** Whether some Form at any depth is live: its onChange is true. */
export function isLive(nodes: PluginNode[]): boolean {
  let found = false;
  const visit = (node: PluginNode) => {
    if (node.type === "Form" && propsOf(node).onChange === true) found = true;
  };
  for (const node of nodes ?? []) walkNode(node, visit);
  return found;
}

/** Whether the first of the nodes is of type. */
export const firstIs = (nodes: PluginNode[], type: string): boolean =>
  nodes?.[0]?.type === type;

/** The title of the first node when it is a PageHeader with one, else fallback. */
export function viewTitle(nodes: PluginNode[], fallback: string): string {
  const first = nodes?.[0];
  if (first?.type !== "PageHeader") return fallback;
  const title = wordsText(propsOf(first).title);
  return title || fallback;
}
