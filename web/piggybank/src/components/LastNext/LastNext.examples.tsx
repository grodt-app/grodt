import type { Example } from "#internal/examples";
import { Button } from "../Button/Button";
import { LastNext } from "./LastNext";

export const examples: Example[] = [
  {
    name: "Last and next",
    render: () => (
      <LastNext
        label="Backups"
        items={[
          {
            label: "Last backup",
            value: "Today, 03:30",
            line: "Stored in 2 locations",
          },
          {
            label: "Next backup",
            value: "Tomorrow, 03:30",
            line: "Daily at 03:30",
          },
        ]}
        notes={[{ text: "Kept for 7 days" }]}
        action={<Button>Back up now</Button>}
      />
    ),
  },
  {
    name: "Busy",
    render: () => (
      <LastNext
        label="Backups"
        items={[
          { label: "Last backup", value: "Today, 03:30" },
          { label: "Next backup", value: "In a moment", busy: true },
        ]}
      />
    ),
  },
  {
    name: "Danger",
    render: () => (
      <LastNext
        label="Backups"
        items={[
          {
            label: "Last backup",
            value: "Yesterday, 03:30",
            line: "The last one failed",
            lineTone: "danger",
          },
          { label: "Next backup", value: "Tomorrow, 03:30" },
        ]}
        notes={[{ text: "No backup was stored.", tone: "danger" }]}
      />
    ),
  },
];
