import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { FigureProps } from "./Figure";

export const plugins: PluginSpec[] = [
  definePlugin<FigureProps>("Figure", {
    props: {
      figure: {
        kind: "item",
        required: true,
        shape: {
          text: { kind: "words", required: true },
          direction: {
            kind: "enum",
            values: ["up", "down", "flat"],
            required: true,
          },
        },
      },
      size: { kind: "enum", values: ["default", "small"] },
    },
    example: {
      name: "Plugin",
      node: {
        type: "Figure",
        props: {
          figure: {
            text: [{ text: "+€1,234.56" }],
            direction: "up",
          },
        },
      },
    },
  }),
];
