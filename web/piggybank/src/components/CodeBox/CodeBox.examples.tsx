import type { Example } from "#internal/examples";
import { CodeBox } from "./CodeBox";

export const examples: Example[] = [
  {
    name: "Emergency kit",
    render: () => (
      <CodeBox
        label="Emergency kit"
        text={"Grodt backup emergency kit\nword one word two word three"}
        copyLabel="Copy"
        copiedLabel="Copied"
        copyFailedLabel="Could not copy"
      />
    ),
  },
];
