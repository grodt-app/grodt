import type { Example } from "#internal/examples";
import { FileButton } from "./FileButton";

export const examples: Example[] = [
  {
    name: "Secondary",
    render: () => (
      <FileButton
        label="Choose a file"
        accept=".csv,text/csv"
        onFile={() => {}}
      />
    ),
  },
  {
    name: "Primary",
    render: () => (
      <FileButton
        label="Choose a file"
        accept=".csv,text/csv"
        onFile={() => {}}
        variant="primary"
      />
    ),
  },
];
