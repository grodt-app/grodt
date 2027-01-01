import { definePlugin, type PluginSpec, shapeOf } from "#internal/plugin-spec";
import type { MenuItem } from "../Menu/Menu";
import type { PageHeaderProps } from "./PageHeader";

export const plugins: PluginSpec[] = [
  definePlugin<PageHeaderProps>("PageHeader", {
    props: {
      title: { kind: "words", required: true },
      line: { kind: "words" },
      chip: { kind: "node" },
      action: { kind: "node" },
      menu: {
        kind: "items",
        shape: shapeOf<MenuItem>({
          label: { kind: "words", required: true },
          onSelect: { kind: "target", required: true },
          tone: { kind: "enum", values: ["default", "danger"] },
          checked: { kind: "bool" },
        }),
      },
    },
    example: {
      name: "Without back",
      node: {
        type: "PageHeader",
        props: { title: [{ text: "Portfolios" }] },
      },
    },
  }),
];
