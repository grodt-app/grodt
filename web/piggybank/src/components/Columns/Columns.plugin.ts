import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { ColumnsProps } from "./Columns";

export const plugins: PluginSpec[] = [
  definePlugin<ColumnsProps>("Columns", {
    props: {
      children: { kind: "nodes" },
    },
    example: {
      name: "Two columns",
      node: {
        type: "Columns",
        props: {
          children: [
            {
              type: "Card",
              props: {
                padded: true,
                children: [
                  {
                    type: "Text",
                    props: { children: [{ text: "One column." }] },
                  },
                ],
              },
            },
            {
              type: "Card",
              props: {
                padded: true,
                children: [
                  {
                    type: "Text",
                    props: { children: [{ text: "Another column." }] },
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
