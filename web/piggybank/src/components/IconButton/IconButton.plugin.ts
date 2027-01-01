import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { IconButtonProps } from "./IconButton";

export const plugins: PluginSpec[] = [
  definePlugin<IconButtonProps>("IconButton", {
    props: {
      icon: { kind: "icon", required: true },
      label: { kind: "words", required: true },
      tone: { kind: "enum", values: ["default", "muted"] },
      onPress: { kind: "target" },
    },
    example: {
      name: "Default",
      node: {
        type: "IconButton",
        props: {
          icon: "more",
          label: [{ text: "More" }],
        },
      },
    },
  }),
];
