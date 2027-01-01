import type { Example } from "#internal/examples";
import { Inline } from "../Inline/Inline";
import { Text } from "../Text/Text";
import { Spinner } from "./Spinner";

export const examples: Example[] = [
  {
    name: "Default",
    render: () => (
      <Inline gap="sm">
        <Spinner label="Loading" />
        <Text tone="muted">Loading</Text>
      </Inline>
    ),
  },
  {
    name: "Small",
    render: () => (
      <Inline gap="sm">
        <Spinner label="Loading" size="icon-small" />
        <Text tone="muted">Loading</Text>
      </Inline>
    ),
  },
];
