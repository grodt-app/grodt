import type { Example } from "#internal/examples";
import { Text } from "../Text/Text";
import { Button } from "./Button";

export const examples: Example[] = [
  {
    name: "Action",
    render: () => <Button>Add brokerage</Button>,
  },
  {
    name: "Inside an ink surface",
    render: () => (
      <Button>
        <Text inline>Add brokerage</Text>
      </Button>
    ),
  },
  {
    name: "Primary",
    render: () => <Button variant="primary">Add portfolio</Button>,
  },
  {
    name: "Secondary",
    render: () => <Button variant="secondary">Disable</Button>,
  },
  {
    name: "Danger",
    render: () => <Button variant="danger">Delete</Button>,
  },
  {
    name: "Text",
    render: () => <Button variant="text">See all</Button>,
  },
  {
    name: "Wide",
    render: () => (
      <Button variant="secondary" wide>
        Remove
      </Button>
    ),
  },
  {
    name: "Disabled",
    render: () => (
      <Button variant="primary" disabled>
        Save
      </Button>
    ),
  },
  {
    name: "Pending",
    render: () => (
      <Button variant="primary" pending>
        Save
      </Button>
    ),
  },
  {
    name: "Link",
    render: () => <Button to="/settings">Settings</Button>,
  },
];
