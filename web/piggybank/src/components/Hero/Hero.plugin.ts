import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { HeroProps } from "./Hero";

export const plugins: PluginSpec[] = [
  definePlugin<HeroProps>("Hero", {
    props: {
      label: { kind: "words", required: true },
      value: { kind: "words", required: true },
      badge: { kind: "node" },
      children: { kind: "nodes" },
    },
    example: {
      name: "Plugin",
      node: {
        type: "Hero",
        props: {
          label: [{ text: "Net worth" }],
          value: [{ text: "€12,345.67" }],
          badge: {
            type: "Badge",
            props: { children: [{ text: "Partial" }] },
          },
          children: [
            {
              type: "Text",
              props: { children: [{ text: "Paid in €10,000.00" }] },
            },
          ],
        },
      },
    },
  }),
];
