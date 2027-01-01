import type { Example } from "#internal/examples";
import { Text } from "../Text/Text";
import { Card } from "./Card";

export const examples: Example[] = [
  {
    name: "Card",
    render: () => (
      <Card>
        <Text>Rows set the rhythm of a card.</Text>
      </Card>
    ),
  },
  {
    name: "Padded",
    render: () => (
      <Card padded>
        <Text>A card padded on every side.</Text>
      </Card>
    ),
  },
];
