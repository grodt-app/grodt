import type { Example } from "#internal/examples";
import { Tile } from "./Tile";

export const examples: Example[] = [
  {
    name: "Default",
    render: () => <Tile icon="deposit" />,
  },
  {
    name: "Small",
    render: () => <Tile icon="deposit" size="small" />,
  },
  {
    name: "A symbol's letters",
    render: () => <Tile text="VWCE" />,
  },
];
