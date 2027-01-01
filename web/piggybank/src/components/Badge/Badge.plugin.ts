import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { BadgeProps } from "./Badge";

export const plugins: PluginSpec[] = [
  definePlugin<BadgeProps>("Badge", {
    props: {
      stale: { kind: "bool" },
      children: { kind: "words", required: true },
    },
    example: {
      name: "Plain",
      node: {
        type: "Badge",
        props: { children: [{ text: "Excluded from net worth" }] },
      },
    },
  }),
];
