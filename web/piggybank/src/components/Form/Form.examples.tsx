import type { Example } from "#internal/examples";
import { FormAlert } from "../FormAlert/FormAlert";
import { Submit } from "../Submit/Submit";
import { TextField } from "../TextField/TextField";
import { Form } from "./Form";

export const examples: Example[] = [
  {
    name: "Fields and a submit",
    render: () => (
      <Form onSubmit={() => {}} label="New portfolio">
        <TextField name="name" label="Name" defaultValue="House" />
        <TextField name="note" label="Note" hint="Optional." />
        <Submit pending={false}>Add portfolio</Submit>
      </Form>
    ),
  },
  {
    name: "With an alert",
    render: () => (
      <Form onSubmit={() => {}} label="Change the name">
        <TextField name="name" label="Name" defaultValue="House" />
        <FormAlert message="That name is taken." />
        <Submit pending={false}>Save</Submit>
      </Form>
    ),
  },
  {
    name: "With an error",
    render: () => (
      <Form
        onSubmit={() => {}}
        error={new Error("That name is taken.")}
        label="Change the name"
      >
        <TextField
          name="name"
          label="Name"
          defaultValue="House"
          error="That name is taken."
        />
        <Submit pending={false}>Save</Submit>
      </Form>
    ),
  },
];
