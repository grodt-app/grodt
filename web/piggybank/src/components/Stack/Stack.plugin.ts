import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { StackProps } from "./Stack";

export const plugins: PluginSpec[] = [
  definePlugin<StackProps>("Stack", {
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
      align: { kind: "enum", values: ["start", "center", "end", "stretch"] },
      children: { kind: "nodes" },
    },
    example: {
      name: "Default",
      node: {
        type: "Stack",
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
