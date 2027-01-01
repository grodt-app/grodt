import type { Example } from "#internal/examples";
import { BulletList } from "./BulletList";

export const examples: Example[] = [
  {
    name: "Items",
    render: () => (
      <BulletList
        items={[
          "Settings: apiKey",
          "Jobs: nightly",
          "Outside services: example-api",
        ]}
      />
    ),
  },
  {
    name: "One item",
    render: () => <BulletList items={["Settings: apiKey"]} />,
  },
];
