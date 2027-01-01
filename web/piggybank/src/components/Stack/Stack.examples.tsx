import type { Example } from "#internal/examples";
import { Text } from "../Text/Text";
import { Stack } from "./Stack";

/** Two lines, so an alignment shows. */
function Pair() {
  return (
    <>
      <Text>Cash</Text>
      <Text>Investments</Text>
    </>
  );
}

export const examples: Example[] = [
  {
    name: "Default",
    render: () => (
      <Stack>
        <Pair />
      </Stack>
    ),
  },
  {
    name: "Large gap",
    render: () => (
      <Stack gap="lg">
        <Pair />
      </Stack>
    ),
  },
  {
    name: "Align start",
    render: () => (
      <Stack align="start">
        <Pair />
      </Stack>
    ),
  },
  {
    name: "Align center",
    render: () => (
      <Stack align="center">
        <Pair />
      </Stack>
    ),
  },
  {
    name: "Align end",
    render: () => (
      <Stack align="end">
        <Pair />
      </Stack>
    ),
  },
  {
    name: "Align stretch",
    render: () => (
      <Stack align="stretch">
        <Pair />
      </Stack>
    ),
  },
];
