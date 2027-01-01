import type { Example } from "#internal/examples";
import { TextField } from "../TextField/TextField";
import { FieldGroup } from "./FieldGroup";

export const examples: Example[] = [
  {
    name: "Fields",
    render: () => (
      <FieldGroup title="Example API" note="Now: none a minute.">
        <TextField name="perMinute" label="Requests a minute" />
        <TextField name="perDay" label="Requests a day" />
      </FieldGroup>
    ),
  },
  {
    name: "Without a note",
    render: () => (
      <FieldGroup title="Example API">
        <TextField name="perMinute" label="Requests a minute" />
      </FieldGroup>
    ),
  },
];
