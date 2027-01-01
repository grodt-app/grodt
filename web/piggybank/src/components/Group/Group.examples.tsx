import type { Example } from "#internal/examples";
import { GroupRow } from "../GroupRow/GroupRow";
import { Group } from "./Group";

export const examples: Example[] = [
  {
    name: "Titled",
    render: () => (
      <Group title="Settings" note="These apply to every portfolio.">
        <GroupRow label="Currency" value="CHF" />
        <GroupRow label="Date format" value="Tue, 24 Nov 2026" />
      </Group>
    ),
  },
  {
    name: "Plain",
    render: () => (
      <Group>
        <GroupRow label="Currency" value="CHF" />
      </Group>
    ),
  },
];
