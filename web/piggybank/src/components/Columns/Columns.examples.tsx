import type { Example } from "#internal/examples";
import { Card } from "../Card/Card";
import { Text } from "../Text/Text";
import { Columns } from "./Columns";

export const examples: Example[] = [
  {
    name: "Two columns",
    render: () => (
      <Columns>
        <Card padded>
          <Text>One column.</Text>
        </Card>
        <Card padded>
          <Text>Another column.</Text>
        </Card>
      </Columns>
    ),
  },
];
