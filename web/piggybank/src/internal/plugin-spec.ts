export type FieldKind =
  | "text"
  | "decimal"
  | "date"
  | "select"
  | "account"
  | "portfolio"
  | "bool";

export type PropSpec =
  | { kind: "words"; required?: true; doc?: string }
  | { kind: "string"; required?: true; doc?: string }
  | { kind: "bool"; required?: true; default?: true; doc?: string }
  | { kind: "number"; required?: true; doc?: string }
  | { kind: "icon"; required?: true; doc?: string }
  | { kind: "enum"; values: string[]; required?: true; doc?: string }
  | { kind: "enum"; values: number[]; required?: true; doc?: string }
  | { kind: "node"; required?: true; doc?: string }
  | { kind: "nodes"; required?: true; doc?: string }
  | { kind: "target"; required?: true; doc?: string }
  | { kind: "options"; required?: true; doc?: string }
  | {
      kind: "items";
      shape: Record<string, PropSpec>;
      required?: true;
      doc?: string;
    }
  | {
      kind: "item";
      shape: Record<string, PropSpec>;
      required?: true;
      doc?: string;
    };

/** One catalogue example of a component, as a plugin would send it: the example's name and its node. */
export type PluginExample = {
  name: string;
  node: { type: string; props: Record<string, unknown> };
};

export type PluginSpec = {
  component: string;
  field?: FieldKind;
  props: Record<string, PropSpec>;
  example?: PluginExample;
};

export type AllKeys<T> = T extends unknown ? keyof T : never;

export function definePlugin<P>(
  component: string,
  spec: {
    field?: FieldKind;
    props: { [K in AllKeys<P> & string]?: PropSpec };
    example?: PluginExample;
  },
): PluginSpec {
  const out: PluginSpec = {
    component,
    props: spec.props as Record<string, PropSpec>,
  };
  if (spec.field !== undefined) {
    out.field = spec.field;
  }
  if (spec.example !== undefined) {
    out.example = spec.example;
  }
  return out;
}

export function shapeOf<T>(
  shape: {
    [K in AllKeys<T> & string]?: PropSpec;
  },
): Record<string, PropSpec> {
  return shape as Record<string, PropSpec>;
}

type SchemaProp = {
  kind: PropSpec["kind"];
  required?: true;
  default?: true;
  values?: string[] | number[];
  shape?: Record<string, SchemaProp>;
  doc?: string;
};

function sortedProps(
  props: Record<string, PropSpec>,
): Record<string, SchemaProp> {
  const out: Record<string, SchemaProp> = {};
  for (const name of Object.keys(props).sort()) {
    out[name] = schemaProp(props[name]);
  }
  return out;
}

function schemaProp(spec: PropSpec): SchemaProp {
  const out: SchemaProp = { kind: spec.kind };
  if (spec.required !== undefined) {
    out.required = spec.required;
  }
  if (spec.kind === "bool" && spec.default !== undefined) {
    out.default = spec.default;
  }
  if (spec.kind === "enum") {
    out.values = spec.values;
  }
  if (spec.kind === "items" || spec.kind === "item") {
    out.shape = sortedProps(spec.shape);
  }
  if (spec.doc !== undefined) {
    out.doc = spec.doc;
  }
  return out;
}

export function schemaOf(specs: PluginSpec[], icons: string[]): string {
  const components: Record<
    string,
    { field?: FieldKind; props: Record<string, SchemaProp> }
  > = {};
  const sorted = [...specs].sort((a, b) =>
    a.component < b.component ? -1 : a.component > b.component ? 1 : 0,
  );
  for (const spec of sorted) {
    if (spec.component in components) {
      throw new Error(`duplicate plugin component: ${spec.component}`);
    }
    components[spec.component] =
      spec.field === undefined
        ? { props: sortedProps(spec.props) }
        : { field: spec.field, props: sortedProps(spec.props) };
  }
  return `${JSON.stringify({ icons: [...icons].sort(), components }, null, 2)}\n`;
}
