import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { AmountFieldProps } from "./AmountField";

export const plugins: PluginSpec[] = [
  definePlugin<AmountFieldProps>("AmountField", {
    field: "decimal",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      required: { kind: "bool" },
      defaultValue: { kind: "string" },
    },
  }),
];
