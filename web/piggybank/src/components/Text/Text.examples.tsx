import type { Example } from "#internal/examples";
import { Stack } from "../Stack/Stack";
import { Text } from "./Text";

export const examples: Example[] = [
  {
    name: "Body",
    render: () => <Text>Cash and investments, in the body style.</Text>,
  },
  {
    name: "Body strong",
    render: () => <Text variant="body-strong">Cash and investments</Text>,
  },
  {
    name: "Display",
    render: () => <Text variant="display">€12,345.67</Text>,
  },
  {
    name: "Headline",
    render: () => <Text variant="headline">Portfolio</Text>,
  },
  {
    name: "Title",
    render: () => <Text variant="title">Holdings</Text>,
  },
  {
    name: "Label",
    render: () => <Text variant="label">As of today</Text>,
  },
  {
    name: "Sheet title",
    render: () => <Text variant="sheet-title">New transaction</Text>,
  },
  {
    name: "Small",
    render: () => <Text variant="small">Updated a minute ago</Text>,
  },
  {
    name: "Badge",
    render: () => <Text variant="badge">New</Text>,
  },
  {
    name: "Amount",
    render: () => <Text variant="amount">€12,345.67</Text>,
  },
  {
    name: "Tones",
    render: () => (
      <Stack>
        <Text>Default</Text>
        <Text tone="muted">Muted</Text>
        <Text tone="danger">Danger</Text>
      </Stack>
    ),
  },
  {
    name: "Inline",
    render: () => (
      <Text>
        Cash{" "}
        <Text inline variant="body-strong">
          €1,234.56
        </Text>
      </Text>
    ),
  },
  {
    name: "Truncated",
    render: () => <Text truncate>A name too long for the row it sits in</Text>,
  },
  {
    name: "Preserved lines",
    render: () => <Text preserveLines>{"Cash\nInvestments"}</Text>,
  },
];
