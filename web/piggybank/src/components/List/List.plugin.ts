import { definePlugin, type PluginSpec, shapeOf } from "#internal/plugin-spec";
import type { ListItem, ListProps } from "./List";

export const plugins: PluginSpec[] = [
  definePlugin<ListProps>("List", {
    props: {
      items: {
        kind: "items",
        required: true,
        shape: shapeOf<ListItem>({
          title: { kind: "words", required: true },
          label: { kind: "words" },
          detail: { kind: "words" },
          badge: { kind: "node" },
          value: { kind: "node" },
          avatar: { kind: "node" },
          note: { kind: "words" },
          wrap: { kind: "bool" },
          muted: { kind: "bool" },
          onPress: { kind: "target" },
        }),
      },
    },
    example: {
      name: "Plain",
      node: {
        type: "List",
        props: {
          items: [
            {
              title: [{ text: "Excluded" }],
              note: [{ text: "Not counted" }],
            },
          ],
        },
      },
    },
  }),
];
