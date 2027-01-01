import type { ChartPanelExplain } from "@grodt/piggybank";
import { expect, test } from "vitest";
import type { Chart, ChartParts } from "./api.gen";
import { explainChange, minus, plus } from "./explain";

const up = (text: string) => ({ text, direction: "up" });

const chart = (
  parts: ChartParts | null,
  change = "+379,01 EUR",
  ret = "+3,52%",
): Chart => ({ change: up(change), return: up(ret), points: [], parts });

const sinceJune: ChartParts = {
  start: "3 Jun 2026",
  startValue: "7966,38 EUR",
  paidIn: "2800,00 EUR",
  withdrawn: "0,00 EUR",
  endValue: "11 145,39 EUR",
};

const cases: [string, Chart, string, ChartPanelExplain | undefined][] = [
  ["a price chart has no workings", chart(null), "6M", undefined],
  [
    "a range with a start",
    chart(sinceJune),
    "6M",
    {
      label: "How the change is worked out",
      title: "Change, past 6 months",
      rows: [
        { id: "value", label: "Value today", value: "11 145,39 EUR" },
        {
          id: "start",
          label: "Value on 3 Jun 2026",
          value: "−7966,38 EUR",
        },
        { id: "paidIn", label: "Paid in", value: "−2800,00 EUR" },
        { id: "withdrawn", label: "Withdrawn", value: "0,00 EUR" },
      ],
      result: { label: "Change", value: "+379,01 EUR" },
      note: "Return +3,52%: the change ÷ (value on 3 Jun 2026 + paid in).",
    },
  ],
  [
    "since the start without a start",
    chart(
      {
        start: null,
        startValue: null,
        paidIn: "8259,12 EUR",
        withdrawn: "0,00 EUR",
        endValue: "11 145,39 EUR",
      },
      "+2886,27 EUR",
      "+34,95%",
    ),
    "ALL",
    {
      label: "How the profit is worked out",
      title: "Profit since the start",
      rows: [
        { id: "value", label: "Value today", value: "11 145,39 EUR" },
        { id: "paidIn", label: "Paid in", value: "−8259,12 EUR" },
        { id: "withdrawn", label: "Withdrawn", value: "0,00 EUR" },
      ],
      result: { label: "Profit", value: "+2886,27 EUR" },
      note: "Return +34,95%: the profit ÷ what you paid in.",
    },
  ],
  [
    "a year without a start",
    chart(
      {
        start: null,
        startValue: null,
        paidIn: "10000,00 EUR",
        withdrawn: "0,00 EUR",
        endValue: "10 100,00 EUR",
      },
      "+100,00 EUR",
      "+1,00%",
    ),
    "1Y",
    {
      label: "How the change is worked out",
      title: "Change, past year",
      rows: [
        { id: "value", label: "Value today", value: "10 100,00 EUR" },
        { id: "paidIn", label: "Paid in", value: "−10000,00 EUR" },
        { id: "withdrawn", label: "Withdrawn", value: "0,00 EUR" },
      ],
      result: { label: "Change", value: "+100,00 EUR" },
      note: "Return +1,00%: the change ÷ paid in.",
    },
  ],
  [
    "a withdrawal is added back",
    chart({ ...sinceJune, withdrawn: "250,00 EUR" }),
    "6M",
    {
      label: "How the change is worked out",
      title: "Change, past 6 months",
      rows: [
        { id: "value", label: "Value today", value: "11 145,39 EUR" },
        {
          id: "start",
          label: "Value on 3 Jun 2026",
          value: "−7966,38 EUR",
        },
        { id: "paidIn", label: "Paid in", value: "−2800,00 EUR" },
        { id: "withdrawn", label: "Withdrawn", value: "+250,00 EUR" },
      ],
      result: { label: "Change", value: "+379,01 EUR" },
      note: "Return +3,52%: the change ÷ (value on 3 Jun 2026 + paid in).",
    },
  ],
];

for (const [name, c, range, want] of cases) {
  test(name, () => {
    expect(explainChange(c, range)).toEqual(want);
  });
}

const signs: [string, (figure: string) => string, string, string][] = [
  ["minus", minus, "−€100.00", "+€100.00"],
  ["minus", minus, "-1 235 Ft", "+1 235 Ft"],
  ["plus", plus, "−€5.00", "−€5.00"],
];

for (const [name, sign, given, want] of signs) {
  test(`${name}(${given}) is ${want}`, () => {
    expect(sign(given)).toEqual(want);
  });
}
