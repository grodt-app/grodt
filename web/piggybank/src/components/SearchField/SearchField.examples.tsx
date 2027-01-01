import { useState } from "react";
import type { Example } from "#internal/examples";
import { SearchField } from "./SearchField";

function SearchExample({ initial }: { initial: string }) {
  const [value, setValue] = useState(initial);
  return (
    <SearchField
      label="Search instruments"
      value={value}
      onChange={setValue}
      placeholder="VWCE or a name"
      maxLength={100}
    />
  );
}

export const examples: Example[] = [
  {
    name: "Empty",
    render: () => <SearchExample initial="" />,
  },
  {
    name: "With text",
    render: () => <SearchExample initial="VWCE" />,
  },
];
