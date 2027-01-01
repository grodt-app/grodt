import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { MoneyFieldProps } from "./MoneyField";

export const plugins: PluginSpec[] = [
  definePlugin<MoneyFieldProps>("MoneyField", {
    field: "decimal",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      hint: { kind: "words" },
      required: { kind: "bool" },
      defaultValue: { kind: "string" },
    },
  }),
];
