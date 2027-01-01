import { useState } from "react";
import type { Example } from "#internal/examples";
import { RadioList } from "./RadioList";

const options: [string, string][] = [
  ["move", "Move them to another portfolio"],
  ["keep", "Keep them, with no portfolio"],
  ["delete", "Delete them"],
];

function Choice({ initial }: { initial: string }) {
  const [value, setValue] = useState(initial);
  return (
    <RadioList
      legend="Its transactions"
      name="transactions"
      value={value}
      options={options}
      onChange={setValue}
    />
  );
}

export const examples: Example[] = [
  {
    name: "One chosen",
    render: () => <Choice initial="keep" />,
  },
  {
    name: "With an error",
    render: () => (
      <RadioList
        legend="Its transactions"
        name="transactions"
        value=""
        options={options}
        onChange={() => {}}
        required
        error="Choose what becomes of the transactions."
      />
    ),
  },
];
