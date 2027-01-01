import type { Example } from "#internal/examples";
import { icons } from "#internal/icons";
import { Stack } from "../Stack/Stack";
import type { IconName } from "./Icon";
import { Icon } from "./Icon";

const names = Object.keys(icons) as IconName[];

export const examples: Example[] = [
  ...names.map((name) => ({
    name,
    render: () => <Icon name={name} label={name} />,
  })),
  {
    name: "Sizes",
    render: () => (
      <Stack gap="sm">
        <Icon name="settings" size="icon" label="Icon" />
        <Icon name="settings" size="icon-small" label="Icon, small" />
        <Icon name="settings" size="tick" label="Tick" />
      </Stack>
    ),
  },
  {
    name: "Every icon",
    render: () => (
      <Stack gap="sm">
        {names.map((name) => (
          <Icon key={name} name={name} label={name} />
        ))}
      </Stack>
    ),
  },
];
