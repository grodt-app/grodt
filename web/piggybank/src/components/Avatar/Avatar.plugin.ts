import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { AvatarProps } from "./Avatar";

export const plugins: PluginSpec[] = [
  definePlugin<AvatarProps>("Avatar", {
    props: {
      name: { kind: "words" },
      empty: { kind: "bool" },
      size: {
        kind: "enum",
        values: ["mini", "default", "medium", "large"],
      },
    },
    example: {
      name: "Initials",
      node: {
        type: "Avatar",
        props: { name: [{ text: "Erste Bank" }] },
      },
    },
  }),
];
