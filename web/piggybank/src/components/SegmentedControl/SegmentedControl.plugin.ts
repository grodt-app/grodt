import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { SegmentedControlProps } from "./SegmentedControl";

export const plugins: PluginSpec[] = [
  definePlugin<SegmentedControlProps>("SegmentedControl", {
    field: "select",
    props: {
      legend: { kind: "words", required: true },
      name: { kind: "string", required: true },
      value: { kind: "string", required: true },
      options: { kind: "options", required: true },
      fill: { kind: "bool" },
    },
  }),
];
