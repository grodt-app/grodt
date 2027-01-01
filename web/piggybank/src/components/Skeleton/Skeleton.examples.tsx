import type { Example } from "#internal/examples";
import { Skeleton } from "./Skeleton";

export const examples: Example[] = [
  {
    name: "One line",
    render: () => <Skeleton label="Loading" lines={1} />,
  },
  {
    name: "Two lines",
    render: () => <Skeleton label="Loading" lines={2} />,
  },
  {
    name: "Three lines",
    render: () => <Skeleton label="Loading" lines={3} />,
  },
];
