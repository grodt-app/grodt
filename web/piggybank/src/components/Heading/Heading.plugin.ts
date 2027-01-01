import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { HeadingProps } from "./Heading";

export const plugins: PluginSpec[] = [
  definePlugin<HeadingProps>("Heading", {
    props: {
      level: { kind: "enum", values: [1, 2, 3], required: true },
      variant: { kind: "enum", values: ["default", "label"] },
      tone: { kind: "enum", values: ["default", "muted"] },
      truncate: { kind: "bool" },
      children: { kind: "words", required: true },
    },
    example: {
      name: "Level 2",
      node: {
        type: "Heading",
        props: {
          level: 2,
          children: [{ text: "Holdings" }],
        },
      },
    },
  }),
];
