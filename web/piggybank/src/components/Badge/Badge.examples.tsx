import type { Example } from "#internal/examples";
import { Badge } from "./Badge";

export const examples: Example[] = [
  {
    name: "Plain",
    render: () => <Badge>Excluded from net worth</Badge>,
  },
  {
    name: "Stale",
    render: () => <Badge stale>Stale</Badge>,
  },
];
