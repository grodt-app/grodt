import { useState } from "react";
import type { Example } from "#internal/examples";
import { Group } from "../Group/Group";
import { GroupRow } from "../GroupRow/GroupRow";
import { DateField } from "./DateField";

const common = {
  name: "date",
  label: "Date",
  today: "2026-11-30",
  max: "2026-11-30",
  locale: "en-GB",
  previousMonthLabel: "Previous month",
  nextMonthLabel: "Next month",
  todayLabel: "Today",
  yesterdayLabel: "Yesterday",
};

function ControlledDate() {
  const [value, setValue] = useState("2026-11-24");
  return (
    <DateField
      {...common}
      defaultValue="2026-11-24"
      value={value}
      onChange={setValue}
    />
  );
}

export const examples: Example[] = [
  {
    name: "Today",
    render: () => <DateField {...common} defaultValue="2026-11-30" />,
  },
  {
    name: "Yesterday",
    render: () => <DateField {...common} defaultValue="2026-11-29" />,
  },
  {
    name: "Empty",
    render: () => (
      <DateField {...common} defaultValue="" emptyLabel="Choose a date" />
    ),
  },
  {
    name: "Another day",
    render: () => <DateField {...common} defaultValue="2026-11-24" />,
  },
  {
    name: "Controlled",
    render: () => <ControlledDate />,
  },
  {
    name: "With an error",
    render: () => (
      <DateField {...common} defaultValue="2026-11-30" error="Pick a day." />
    ),
  },
  {
    name: "In a group with a row after",
    render: () => (
      <Group>
        <DateField {...common} defaultValue="2026-11-30" />
        <GroupRow label="Account" value="Main" />
      </Group>
    ),
  },
  {
    name: "Without a last day",
    render: () => (
      <DateField
        {...common}
        max={undefined}
        defaultValue="2026-11-24"
        onChange={() => {}}
      />
    ),
  },
];
