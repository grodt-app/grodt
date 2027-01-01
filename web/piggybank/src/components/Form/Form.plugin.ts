import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { FormProps } from "./Form";

export const plugins: PluginSpec[] = [
  definePlugin<FormProps>("Form", {
    props: {
      onSubmit: { kind: "target" },
      onChange: {
        kind: "bool",
        doc: "true: a live form; its view is called again as the user types",
      },
      label: { kind: "words" },
      children: { kind: "nodes" },
    },
  }),
];
