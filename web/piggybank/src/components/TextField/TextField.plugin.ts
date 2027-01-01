import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { TextFieldProps } from "./TextField";

export const plugins: PluginSpec[] = [
  definePlugin<TextFieldProps>("TextField", {
    field: "text",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      hint: { kind: "words" },
      required: { kind: "bool" },
      defaultValue: { kind: "string" },
    },
  }),
];
