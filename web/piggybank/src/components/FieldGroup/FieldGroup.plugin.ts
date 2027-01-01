import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { FieldGroupProps } from "./FieldGroup";

export const plugins: PluginSpec[] = [
  definePlugin<FieldGroupProps>("FieldGroup", {
    props: {
      title: { kind: "words", required: true },
      note: { kind: "words" },
      children: { kind: "nodes" },
    },
    example: {
      name: "Fields",
      node: {
        type: "FieldGroup",
        props: {
          title: [{ text: "Example API" }],
          note: [{ text: "Now: none a minute." }],
          children: [
            {
              type: "TextField",
              props: {
                name: "perMinute",
                label: [{ text: "Requests a minute" }],
              },
            },
            {
              type: "TextField",
              props: {
                name: "perDay",
                label: [{ text: "Requests a day" }],
              },
            },
          ],
        },
      },
    },
  }),
];
