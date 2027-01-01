import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { InlineProps } from "./Inline";

export const plugins: PluginSpec[] = [
  definePlugin<InlineProps>("Inline", {
    props: {
      gap: {
        kind: "enum",
        values: [
          "hair",
          "xs",
          "sm",
          "snug",
          "md",
          "cozy",
          "base",
          "card",
          "section",
          "lg",
          "xl",
        ],
      },
      align: {
        kind: "enum",
        values: ["start", "center", "end", "baseline"],
      },
      justify: {
        kind: "enum",
        values: ["start", "center", "end", "between"],
      },
      wrap: { kind: "bool" },
      even: { kind: "bool" },
      children: { kind: "nodes" },
    },
    example: {
      name: "Default",
      node: {
        type: "Inline",
        props: {
          children: [
            {
              type: "Text",
              props: { children: [{ text: "Cash" }] },
            },
            {
              type: "Text",
              props: { children: [{ text: "Investments" }] },
            },
          ],
        },
      },
    },
  }),
];
