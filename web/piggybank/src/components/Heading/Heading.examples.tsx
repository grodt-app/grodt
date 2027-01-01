import type { Example } from "#internal/examples";
import { Stack } from "../Stack/Stack";
import { Heading } from "./Heading";

export const examples: Example[] = [
  {
    name: "Level 1",
    render: () => <Heading level={1}>Portfolio</Heading>,
  },
  {
    name: "Level 2",
    render: () => <Heading level={2}>Holdings</Heading>,
  },
  {
    name: "Level 3",
    render: () => <Heading level={3}>Cash</Heading>,
  },
  {
    name: "A group title",
    render: () => (
      <Heading level={3} variant="label" tone="muted">
        Cash
      </Heading>
    ),
  },
  {
    name: "Every level",
    render: () => (
      <Stack>
        <Heading level={1}>Portfolio</Heading>
        <Heading level={2}>Holdings</Heading>
        <Heading level={3}>Cash</Heading>
      </Stack>
    ),
  },
];
