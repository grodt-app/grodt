import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { RadioListProps } from "./RadioList";

export const plugins: PluginSpec[] = [
  definePlugin<RadioListProps>("RadioList", {
    field: "select",
    props: {
      legend: { kind: "words", required: true },
      name: { kind: "string", required: true },
      value: { kind: "string" },
      options: { kind: "options", required: true },
      required: { kind: "bool" },
    },
  }),
];
