import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { GroupProps } from "./Group";

export const plugins: PluginSpec[] = [
  definePlugin<GroupProps>("Group", {
    props: {
      title: { kind: "words" },
      note: { kind: "words" },
      children: { kind: "nodes" },
    },
    example: {
      name: "Titled",
      node: {
        type: "Group",
        props: {
          title: [{ text: "Settings" }],
          note: [{ text: "These apply to every portfolio." }],
          children: [
            {
              type: "GroupRow",
              props: {
                label: [{ text: "Currency" }],
                value: [{ text: "CHF" }],
              },
            },
            {
              type: "GroupRow",
              props: {
                label: [{ text: "Date format" }],
                value: [{ text: "Tue, 24 Nov 2026" }],
              },
            },
          ],
        },
      },
    },
  }),
];
