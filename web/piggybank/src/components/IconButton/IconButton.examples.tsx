import type { Example } from "#internal/examples";
import { IconButton } from "./IconButton";

export const examples: Example[] = [
  {
    name: "Default",
    render: () => <IconButton icon="more" label="More" />,
  },
  {
    name: "Muted",
    render: () => <IconButton icon="close" label="Close" tone="muted" />,
  },
  {
    name: "Link",
    render: () => (
      <IconButton icon="settings" label="Settings" to="/settings" />
    ),
  },
  {
    name: "Disabled",
    render: () => <IconButton icon="chevron-up" label="Move up" disabled />,
  },
];
