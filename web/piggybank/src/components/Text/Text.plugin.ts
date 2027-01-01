import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { TextProps } from "./Text";

export const plugins: PluginSpec[] = [
  definePlugin<TextProps>("Text", {
    props: {
      variant: {
        kind: "enum",
        values: [
          "display",
          "headline",
          "title",
          "body",
          "label",
          "body-strong",
          "sheet-title",
          "small",
          "badge",
          "amount",
        ],
      },
      tone: { kind: "enum", values: ["default", "muted", "danger"] },
      inline: { kind: "bool" },
      truncate: { kind: "bool" },
      preserveLines: { kind: "bool" },
      children: { kind: "words", required: true },
    },
    example: {
      name: "Body",
      node: {
        type: "Text",
        props: {
          children: [{ text: "Cash and investments, in the body style." }],
        },
      },
    },
  }),
];
