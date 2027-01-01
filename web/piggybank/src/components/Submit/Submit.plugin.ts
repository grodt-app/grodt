import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { SubmitProps } from "./Submit";

export const plugins: PluginSpec[] = [
  definePlugin<SubmitProps>("Submit", {
    props: {
      danger: { kind: "bool" },
      children: { kind: "words", required: true },
    },
  }),
];
