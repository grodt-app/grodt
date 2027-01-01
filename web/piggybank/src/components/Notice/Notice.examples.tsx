import type { Example } from "#internal/examples";
import { Notice } from "./Notice";

export const examples: Example[] = [
  {
    name: "Notice",
    render: () => <Notice>Last backed up a minute ago.</Notice>,
  },
  {
    name: "Error",
    render: () => <Notice tone="error">Could not reach the server.</Notice>,
  },
];
