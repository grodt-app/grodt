import { definePlugin, type PluginSpec, shapeOf } from "#internal/plugin-spec";
import type { SumListProps } from "./SumList";

export const plugins: PluginSpec[] = [
  definePlugin<SumListProps>("SumList", {
    props: {
      rows: {
        kind: "items",
        required: true,
        shape: shapeOf<SumListProps["rows"][number]>({
          label: { kind: "words", required: true },
          value: { kind: "words", required: true },
        }),
      },
      result: {
        kind: "item",
        required: true,
        shape: {
          label: { kind: "words", required: true },
          value: { kind: "node", required: true },
        },
      },
      note: { kind: "words" },
    },
    example: {
      name: "The change of a range",
      node: {
        type: "SumList",
        props: {
          rows: [
            {
              label: [{ text: "Value today" }],
              value: [{ text: "11 145,39 EUR" }],
            },
            {
              label: [{ text: "Value on 3 Jun 2026" }],
              value: [{ text: "−7966,38 EUR" }],
            },
            {
              label: [{ text: "Paid in" }],
              value: [{ text: "−2800,00 EUR" }],
            },
            {
              label: [{ text: "Withdrawn" }],
              value: [{ text: "+0,00 EUR" }],
            },
          ],
          result: {
            label: [{ text: "Change" }],
            value: {
              type: "Text",
              props: { children: [{ text: "+379,01 EUR" }] },
            },
          },
          note: [
            {
              text: "Return +3,52%: the change ÷ (value on 3 Jun 2026 + paid in).",
            },
          ],
        },
      },
    },
  }),
];
