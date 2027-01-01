import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { DateFieldProps } from "./DateField";

export const plugins: PluginSpec[] = [
  definePlugin<DateFieldProps>("DateField", {
    field: "date",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      required: { kind: "bool" },
      defaultValue: { kind: "string" },
      max: { kind: "string" },
    },
  }),
];
