import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { CardProps } from "./Card";

export const plugins: PluginSpec[] = [
  definePlugin<CardProps>("Card", {
    props: {
      padded: { kind: "bool" },
      children: { kind: "nodes" },
    },
    example: {
      name: "Card",
      node: {
        type: "Card",
        props: {
          children: [
            {
              type: "Text",
              props: {
                children: [{ text: "Rows set the rhythm of a card." }],
              },
            },
          ],
        },
      },
    },
  }),
];
