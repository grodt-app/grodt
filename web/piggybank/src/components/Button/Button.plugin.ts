import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { ButtonProps } from "./Button";

export const plugins: PluginSpec[] = [
  definePlugin<ButtonProps>("Button", {
    props: {
      variant: {
        kind: "enum",
        values: ["primary", "action", "secondary", "danger", "text"],
      },
      wide: { kind: "bool" },
      disabled: { kind: "bool" },
      onPress: { kind: "target" },
      children: { kind: "words", required: true },
    },
    example: {
      name: "Action",
      node: {
        type: "Button",
        props: { children: [{ text: "Add brokerage" }] },
      },
    },
  }),
];
