import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { SwitchProps } from "./Switch";

export const plugins: PluginSpec[] = [
  definePlugin<SwitchProps>("Switch", {
    field: "bool",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      checked: { kind: "bool" },
    },
  }),
];
