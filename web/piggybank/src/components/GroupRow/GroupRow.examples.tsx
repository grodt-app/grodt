import { useState } from "react";
import type { Example } from "#internal/examples";
import { Group } from "../Group/Group";
import { GroupRow } from "./GroupRow";

function SelectExample() {
  const [value, setValue] = useState("chf");
  return (
    <Group>
      <GroupRow
        label="Currency"
        select={{
          name: "currency",
          value,
          options: [
            ["chf", "CHF"],
            ["eur", "EUR"],
          ],
          onChange: setValue,
        }}
      />
    </Group>
  );
}

function InputExample() {
  const [value, setValue] = useState("Zurich");
  return (
    <Group>
      <GroupRow
        label="Location"
        input={{ name: "location", value, onChange: setValue }}
      />
    </Group>
  );
}

function UnitInputExample() {
  const [value, setValue] = useState("12.50");
  return (
    <Group>
      <GroupRow
        label="Price"
        input={{
          name: "price",
          value,
          onChange: setValue,
          inputMode: "decimal",
          pattern: "[0-9]+([.][0-9]{1,8})?",
          unit: "EUR",
          formatMessage: "Enter a price, such as 12.50.",
        }}
      />
    </Group>
  );
}

function ToggleExample() {
  const [checked, setChecked] = useState(true);
  return (
    <Group>
      <GroupRow
        label="Count in net worth"
        hint="Shown on Home"
        toggle={{ checked, onChange: setChecked }}
      />
    </Group>
  );
}

function LongHintToggleExample() {
  const [checked, setChecked] = useState(true);
  return (
    <Group>
      <GroupRow
        label="Long-term money"
        hint="Counts on Home: the total, the chart and year by year."
        toggle={{ checked, onChange: setChecked }}
      />
    </Group>
  );
}

function TickExample() {
  const [selected, setSelected] = useState("daily");
  return (
    <Group>
      <GroupRow
        label="Daily"
        tick={{
          selected: selected === "daily",
          onSelect: () => setSelected("daily"),
        }}
      />
      <GroupRow
        label="Weekly"
        tick={{
          selected: selected === "weekly",
          onSelect: () => setSelected("weekly"),
        }}
      />
    </Group>
  );
}

export const examples: Example[] = [
  {
    name: "Value",
    render: () => (
      <Group>
        <GroupRow label="Currency" value="CHF" />
      </Group>
    ),
  },
  {
    name: "Link",
    render: () => (
      <Group>
        <GroupRow label="Brokerages" to="/brokerages" />
      </Group>
    ),
  },
  {
    name: "Press",
    render: () => (
      <Group>
        <GroupRow label="Export" onPress={() => {}} />
      </Group>
    ),
  },
  {
    name: "Select",
    render: () => <SelectExample />,
  },
  {
    name: "Input",
    render: () => <InputExample />,
  },
  {
    name: "Input with a unit",
    render: () => <UnitInputExample />,
  },
  {
    name: "Toggle",
    render: () => <ToggleExample />,
  },
  {
    name: "Toggle with a long hint",
    render: () => <LongHintToggleExample />,
  },
  {
    name: "Tick",
    render: () => <TickExample />,
  },
  {
    name: "Error",
    render: () => (
      <Group>
        <GroupRow label="Currency" value="CHF" error="The rate is stale." />
      </Group>
    ),
  },
];
