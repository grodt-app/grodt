import type { Example } from "#internal/examples";
import { SelectField } from "./SelectField";

const options: [string, string][] = [
  ["week", "Every week"],
  ["day", "Every day"],
  ["month", "Every month"],
];

export const examples: Example[] = [
  {
    name: "Default",
    render: () => (
      <SelectField name="schedule" label="Schedule" options={options} />
    ),
  },
  {
    name: "With a hint",
    render: () => (
      <SelectField
        name="schedule"
        label="Schedule"
        options={options}
        hint="When a backup runs on its own."
      />
    ),
  },
  {
    name: "With an error",
    render: () => (
      <SelectField
        name="schedule"
        label="Schedule"
        options={options}
        error="Choose a schedule."
      />
    ),
  },
  {
    name: "Disabled",
    render: () => (
      <SelectField
        name="schedule"
        label="Schedule"
        options={options}
        disabled
      />
    ),
  },
  {
    name: "Compact",
    render: () => (
      <SelectField
        name="currency"
        label="Currency"
        options={[
          ["EUR", "EUR"],
          ["USD", "USD"],
        ]}
        variant="pill"
      />
    ),
  },
];
