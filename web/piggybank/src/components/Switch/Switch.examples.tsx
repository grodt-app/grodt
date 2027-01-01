import type { Example } from "#internal/examples";
import { Switch } from "./Switch";

export const examples: Example[] = [
  {
    name: "On",
    render: () => (
      <Switch checked onChange={() => {}} label="Count in net worth" />
    ),
  },
  {
    name: "Off",
    render: () => (
      <Switch checked={false} onChange={() => {}} label="Count in net worth" />
    ),
  },
  {
    name: "Disabled",
    render: () => (
      <Switch checked onChange={() => {}} label="Count in net worth" disabled />
    ),
  },
];
