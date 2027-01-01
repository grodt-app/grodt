import type { Example } from "#internal/examples";
import { Legend } from "./Legend";

export const examples: Example[] = [
  {
    name: "Allocation",
    render: () => (
      <Legend
        items={[
          {
            key: "stocks",
            label: "Stocks",
            color: "series-1",
            value: "€1,200.00",
            detail: "60%",
          },
          {
            key: "bonds",
            label: "Bonds",
            color: "series-2",
            value: "€600.00",
            detail: "30%",
          },
          {
            key: "cash",
            label: "Cash",
            color: "series-cash",
            value: "€200.00",
            detail: "10%",
          },
        ]}
      />
    ),
  },
  {
    name: "Label and value only",
    render: () => (
      <Legend
        items={[
          { key: "other", label: "Other", color: "series-other", value: "—" },
        ]}
      />
    ),
  },
  {
    name: "A share over its amount",
    render: () => (
      <Legend
        items={[
          {
            key: "fund",
            label: "Mixed Fund",
            color: "series-1",
            value: "60.00%",
            second: "€600.00",
            detail: "60%",
          },
        ]}
      />
    ),
  },
  {
    name: "Linked rows",
    render: () => (
      <Legend
        items={[
          {
            key: "fund",
            label: "Mixed Fund",
            color: "series-1",
            value: "€600.00",
            detail: "60%",
            to: "/holdings/fund",
          },
        ]}
      />
    ),
  },
];
