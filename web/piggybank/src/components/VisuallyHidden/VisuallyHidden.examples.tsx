import type { Example } from "#internal/examples";
import { Inline } from "../Inline/Inline";
import { Text } from "../Text/Text";
import { VisuallyHidden } from "./VisuallyHidden";

export const examples: Example[] = [
  {
    name: "Beside visible text",
    render: () => (
      <Inline gap="sm">
        <Text>Total</Text>
        <VisuallyHidden>in euro</VisuallyHidden>
      </Inline>
    ),
  },
  {
    name: "Announced when it appears",
    render: () => (
      <Text>
        Travel{" "}
        <VisuallyHidden role="status">moved to position 1 of 2.</VisuallyHidden>
      </Text>
    ),
  },
];
