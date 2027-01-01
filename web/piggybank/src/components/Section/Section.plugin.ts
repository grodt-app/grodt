import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { SectionProps } from "./Section";

export const plugins: PluginSpec[] = [
  definePlugin<SectionProps>("Section", {
    props: {
      title: { kind: "words" },
      label: { kind: "words" },
      badge: { kind: "node" },
      actions: { kind: "nodes" },
      state: {
        kind: "enum",
        values: ["loading", "error", "empty", "ready"],
      },
      emptyLine: { kind: "words" },
      framed: { kind: "bool", default: true },
      children: { kind: "nodes" },
    },
    example: {
      name: "Ready",
      node: {
        type: "Section",
        props: {
          title: [{ text: "Accounts" }],
          children: [
            {
              type: "Text",
              props: { children: [{ text: "Cash and investments" }] },
            },
          ],
        },
      },
    },
  }),
];
