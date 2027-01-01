import { useState } from "react";
import type { Example } from "#internal/examples";
import { SegmentedControl } from "./SegmentedControl";

const options: [string, string][] = [
  ["week", "Week"],
  ["month", "Month"],
  ["year", "Year"],
];

const manyOptions: [string, string][] = [
  ["all", "All"],
  ["deposits", "Deposits"],
  ["withdrawals", "Withdrawals"],
  ["income", "Income"],
  ["fees", "Fees"],
  ["transfers", "Transfers"],
  ["buys", "Buys"],
  ["sells", "Sells"],
];

function PeriodExample({
  initial,
  fill = false,
  options: periodOptions = options,
}: {
  initial: string;
  fill?: boolean;
  options?: [string, string][];
}) {
  const [value, setValue] = useState(initial);
  return (
    <SegmentedControl
      legend="Period"
      name="period"
      value={value}
      options={periodOptions}
      fill={fill}
      onChange={setValue}
    />
  );
}

export const examples: Example[] = [
  {
    name: "Week chosen",
    render: () => <PeriodExample initial="week" />,
  },
  {
    name: "Month chosen",
    render: () => <PeriodExample initial="month" />,
  },
  {
    name: "Spread across its row",
    render: () => <PeriodExample initial="month" fill />,
  },
  {
    name: "Many options",
    render: () => <PeriodExample initial="all" options={manyOptions} />,
  },
];
