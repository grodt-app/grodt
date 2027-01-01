import type { ReactNode } from "react";
import type { Example } from "#internal/examples";
import { Form } from "../Form/Form";
import { TextField } from "../TextField/TextField";
import { Submit } from "./Submit";

const form = (submit: ReactNode) => (
  <Form onSubmit={() => {}}>
    <TextField name="name" label="Name" defaultValue="House" />
    {submit}
  </Form>
);

export const examples: Example[] = [
  {
    name: "Ready",
    render: () => form(<Submit pending={false}>Save</Submit>),
  },
  {
    name: "Pending",
    render: () => form(<Submit pending>Save</Submit>),
  },
  {
    name: "Needs a change",
    render: () =>
      form(
        <Submit pending={false} needsChange>
          Save
        </Submit>,
      ),
  },
  {
    name: "Danger",
    render: () =>
      form(
        <Submit pending={false} danger>
          Delete
        </Submit>,
      ),
  },
];
