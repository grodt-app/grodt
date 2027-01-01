import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { RevealProps } from "./Reveal";

export const plugins: PluginSpec[] = [
  definePlugin<RevealProps>("Reveal", {
    props: {
      label: { kind: "words", required: true },
      children: { kind: "nodes" },
    },
    example: {
      name: "A note",
      node: {
        type: "Reveal",
        props: {
          label: [{ text: "Add a note" }],
          children: [
            {
              type: "TextField",
              props: {
                name: "note",
                label: [{ text: "Note" }],
                hint: [{ text: "Optional." }],
              },
            },
          ],
        },
      },
    },
  }),
];
