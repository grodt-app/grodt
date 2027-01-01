import type { Example } from "#internal/examples";
import { SumList } from "./SumList";

export const examples: Example[] = [
  {
    name: "The change of a range",
    render: () => (
      <SumList
        rows={[
          { id: "today", label: "Value today", value: "11 145,39 EUR" },
          {
            id: "start",
            label: "Value on 3 Jun 2026",
            value: "−7966,38 EUR",
          },
          { id: "paid", label: "Paid in", value: "−2800,00 EUR" },
          { id: "withdrawn", label: "Withdrawn", value: "+0,00 EUR" },
        ]}
        result={{ label: "Change", value: "+379,01 EUR" }}
        note="Return +3,52%: the change ÷ (value on 3 Jun 2026 + paid in)."
      />
    ),
  },
  {
    name: "Profit since the start",
    render: () => (
      <SumList
        rows={[
          { id: "today", label: "Value today", value: "11 145,39 EUR" },
          { id: "paid", label: "Paid in", value: "−8259,12 EUR" },
          { id: "withdrawn", label: "Withdrawn", value: "0,00 EUR" },
        ]}
        result={{ label: "Profit", value: "+2886,27 EUR" }}
        note="Return +34,95%: the profit ÷ what you paid in."
      />
    ),
  },
];
