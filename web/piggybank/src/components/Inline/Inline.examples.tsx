import type { Example } from "#internal/examples";
import { Text } from "../Text/Text";
import { Inline } from "./Inline";

/** A row of two words, so a variant's alignment shows. */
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
      <Inline>
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Justify start",
    render: () => (
      <Inline justify="start">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Justify center",
    render: () => (
      <Inline justify="center">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Justify end",
    render: () => (
      <Inline justify="end">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Justify between",
    render: () => (
      <Inline justify="between">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Align start",
    render: () => (
      <Inline align="start">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Align center",
    render: () => (
      <Inline align="center">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Align end",
    render: () => (
      <Inline align="end">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Align baseline",
    render: () => (
      <Inline align="baseline">
        <Pair />
      </Inline>
    ),
  },
  {
    name: "Wrapping",
    render: () => (
      <Inline wrap>
        <Text>Cash</Text>
        <Text>Investments</Text>
        <Text>Other</Text>
      </Inline>
    ),
  },
  {
    name: "Sharing the row",
    render: () => (
      <Inline even>
        <Pair />
      </Inline>
    ),
  },
];
