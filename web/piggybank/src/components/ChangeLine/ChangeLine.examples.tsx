import type { Example } from "#internal/examples";
import { ChangeLine } from "./ChangeLine";

const explain = {
  label: "How the change is worked out",
  title: "Change, past month",
  rows: [
    { id: "value", label: "Value today", value: "€110.00" },
    { id: "start", label: "Value on 15 Jan 2026", value: "−€100.00" },
    { id: "paidIn", label: "Paid in", value: "€0.00" },
    { id: "withdrawn", label: "Withdrawn", value: "€0.00" },
  ],
  result: { label: "Change", value: "+€10.00" },
  note: "Return +10.0%: the change ÷ (value on 15 Jan 2026 + paid in).",
};

export const examples: Example[] = [
  {
    name: "With the workings",
    render: () => (
      <ChangeLine
        change={{ text: "+€10.00", direction: "up" }}
        return={{ text: "+10.0%", direction: "up" }}
        words="past month"
        changeLabel="Change"
        returnLabel="Return"
        explain={explain}
      />
    ),
  },
  {
    name: "Without the workings",
    render: () => (
      <ChangeLine
        change={{ text: "−€5.00", direction: "down" }}
        return={{ text: "−2.4%", direction: "down" }}
        words="past week"
        changeLabel="Change"
        returnLabel="Return"
      />
    ),
  },
];
