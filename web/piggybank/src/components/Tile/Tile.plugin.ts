import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { TileProps } from "./Tile";

export const plugins: PluginSpec[] = [
  definePlugin<TileProps>("Tile", {
    props: {
      icon: { kind: "icon" },
      text: { kind: "words" },
      size: { kind: "enum", values: ["small", "default"] },
    },
    example: {
      name: "Default",
      node: {
        type: "Tile",
        props: { icon: "deposit" },
      },
    },
  }),
];
