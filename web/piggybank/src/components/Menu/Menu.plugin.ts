import { definePlugin, type PluginSpec, shapeOf } from "#internal/plugin-spec";
import type { MenuItem, MenuProps } from "./Menu";

export const plugins: PluginSpec[] = [
  definePlugin<MenuProps>("Menu", {
    props: {
      items: {
        kind: "items",
        required: true,
        shape: shapeOf<MenuItem>({
          label: { kind: "words", required: true },
          onSelect: { kind: "target", required: true },
          tone: { kind: "enum", values: ["default", "danger"] },
          checked: { kind: "bool" },
        }),
      },
      icon: { kind: "icon" },
      label: { kind: "words" },
      title: { kind: "words" },
    },
    example: {
      name: "Menu",
      node: {
        type: "Menu",
        props: {
          items: [
            {
              label: [{ text: "Edit portfolio" }],
              onSelect: { action: "edit" },
            },
            {
              label: [{ text: "Archive portfolio" }],
              onSelect: { action: "archive" },
            },
          ],
        },
      },
    },
  }),
];
