import type { Example } from "#internal/examples";
import { Menu } from "./Menu";

export const examples: Example[] = [
  {
    name: "Menu",
    render: () => (
      <Menu
        items={[
          { label: "Edit portfolio", onSelect: () => {} },
          { label: "Archive portfolio", onSelect: () => {} },
        ]}
      />
    ),
  },
  {
    name: "Danger",
    render: () => (
      <Menu
        items={[
          { label: "Edit portfolio", onSelect: () => {} },
          { label: "Delete portfolio", tone: "danger", onSelect: () => {} },
        ]}
      />
    ),
  },
  {
    name: "Sort",
    render: () => (
      <Menu
        icon="sort"
        label="Sort: Value, high to low"
        title="Sort by"
        items={[
          {
            label: "Value",
            checked: true,
            end: { icon: "arrow-down", label: "High to low" },
            onSelect: () => {},
          },
          { label: "Gain", checked: false, onSelect: () => {} },
          { label: "Name", checked: false, onSelect: () => {} },
        ]}
      />
    ),
  },
];
