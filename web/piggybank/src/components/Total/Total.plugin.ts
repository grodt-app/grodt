import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { TotalProps } from "./Total";

export const plugins: PluginSpec[] = [
  definePlugin<TotalProps>("Total", {
    props: {
      label: { kind: "words", required: true },
      value: { kind: "words" },
    },
    example: {
      name: "A total",
      node: {
        type: "Total",
        props: {
          label: [{ text: "Amount" }],
          value: [{ text: "€363.00" }],
        },
      },
    },
  }),
];
