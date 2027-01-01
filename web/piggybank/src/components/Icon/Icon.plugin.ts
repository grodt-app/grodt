import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { IconProps } from "./Icon";

export const plugins: PluginSpec[] = [
  definePlugin<IconProps>("Icon", {
    props: {
      name: { kind: "icon", required: true },
      size: { kind: "enum", values: ["icon", "icon-small", "tick"] },
      label: { kind: "words" },
    },
    example: {
      name: "settings",
      node: {
        type: "Icon",
        props: {
          name: "settings",
          label: [{ text: "settings" }],
        },
      },
    },
  }),
];
