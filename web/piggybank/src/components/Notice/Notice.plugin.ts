import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { NoticeProps } from "./Notice";

export const plugins: PluginSpec[] = [
  definePlugin<NoticeProps>("Notice", {
    props: {
      tone: { kind: "enum", values: ["default", "error"] },
      children: { kind: "words", required: true },
    },
    example: {
      name: "Notice",
      node: {
        type: "Notice",
        props: { children: [{ text: "Last backed up a minute ago." }] },
      },
    },
  }),
];
