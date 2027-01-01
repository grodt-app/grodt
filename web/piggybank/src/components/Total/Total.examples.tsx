import type { Example } from "#internal/examples";
import { Total } from "./Total";

export const examples: Example[] = [
  {
    name: "A total",
    render: () => <Total label="Amount" value="€363.00" />,
  },
  {
    name: "Nothing to total",
    render: () => <Total label="Amount" />,
  },
];
