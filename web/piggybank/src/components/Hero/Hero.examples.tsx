import type { Example } from "#internal/examples";
import { Badge } from "../Badge/Badge";
import { Text } from "../Text/Text";
import { Hero } from "./Hero";

export const examples: Example[] = [
  {
    name: "Figures",
    render: () => (
      <Hero
        label="Net worth"
        value="€12,345.67"
        lines={["Paid in €10,000.00 · Withdrawn €1,200.00"]}
      />
    ),
  },
  {
    name: "Partial",
    render: () => (
      <Hero
        label="Net worth"
        value="€12,345.67"
        badge={<Badge>Partial</Badge>}
        lines={["Paid in €10,000.00", "One account is out of date."]}
      />
    ),
  },
  {
    name: "Plugin",
    render: () => (
      <Hero label="Net worth" value="€12,345.67" badge={<Badge>Partial</Badge>}>
        <Text>Paid in €10,000.00</Text>
      </Hero>
    ),
  },
];
