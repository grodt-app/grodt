import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { GroupRowProps } from "./GroupRow";

export const plugins: PluginSpec[] = [
  definePlugin<GroupRowProps>("GroupRow", {
    props: {
      label: { kind: "words", required: true },
      hint: { kind: "words" },
      avatar: { kind: "node" },
      value: { kind: "words" },
      onPress: { kind: "target" },
    },
    example: {
      name: "Value",
      node: {
        type: "GroupRow",
        props: {
          label: [{ text: "Currency" }],
          value: [{ text: "CHF" }],
        },
      },
    },
  }),
];
