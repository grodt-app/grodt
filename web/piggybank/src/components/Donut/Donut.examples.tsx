import type { Example } from "#internal/examples";
import { Donut } from "./Donut";

export const examples: Example[] = [
  {
    name: "Shares",
    render: () => (
      <Donut
        slices={[
          { key: "stocks", ratio: "0.5", color: "series-1" },
          { key: "bonds", ratio: "0.3", color: "series-2" },
          { key: "cash", ratio: "0.2", color: "series-cash" },
        ]}
      />
    ),
  },
  {
    name: "One slice",
    render: () => (
      <Donut slices={[{ key: "cash", ratio: "1", color: "series-cash" }]} />
    ),
  },
];
