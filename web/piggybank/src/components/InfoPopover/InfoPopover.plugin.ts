import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { InfoPopoverProps } from "./InfoPopover";

export const plugins: PluginSpec[] = [
  definePlugin<InfoPopoverProps>("InfoPopover", {
    props: {
      label: { kind: "words", required: true },
      title: { kind: "words", required: true },
      chip: { kind: "words" },
      icon: { kind: "icon" },
      children: { kind: "nodes" },
    },
    example: {
      name: "Chip",
      node: {
        type: "InfoPopover",
        props: {
          label: [{ text: "Not in net worth" }],
          title: [{ text: "Not in net worth" }],
          chip: [{ text: "Not in net worth" }],
          icon: "eye-off",
          children: [
            {
              type: "Text",
              props: {
                children: [
                  {
                    text: "Home leaves Vince out of your net worth. Change it in Edit.",
                  },
                ],
              },
            },
          ],
        },
      },
    },
  }),
];
