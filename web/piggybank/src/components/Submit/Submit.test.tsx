// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { AmountField } from "../AmountField/AmountField";
import { Form } from "../Form/Form";
import { Text } from "../Text/Text";
import { TextField } from "../TextField/TextField";
import { Submit } from "./Submit";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

beforeEach(() => {
  // happy-dom's selector engine does not answer :invalid; answer it from the form's constraint validation.
  const matches = HTMLFormElement.prototype.matches;
  vi.spyOn(HTMLFormElement.prototype, "matches").mockImplementation(function (
    this: HTMLFormElement,
    selector: string,
  ) {
    if (selector === ":invalid") return !this.checkValidity();
    return matches.call(this, selector);
  });
});

const button = (name: string) =>
  screen.getByRole("button", { name }) as HTMLButtonElement;

const currency = <Text variant="body-strong">EUR</Text>;
const formatMessage = (example: string) =>
  `Enter an amount, such as ${example}.`;

function ControlledForm({ submitFirst }: { submitFirst: boolean }) {
  const [value, setValue] = useState("12.50");
  return (
    <Form onSubmit={() => {}}>
      {submitFirst && <Submit pending={false}>Save</Submit>}
      <button type="button" onClick={() => setValue("12.50")}>
        Replace
      </button>
      <AmountField
        name="amount"
        label="Amount"
        value={value}
        onChange={setValue}
        locale="en-GB"
        formatMessage={formatMessage}
        currency={currency}
      />
      {!submitFirst && <Submit pending={false}>Save</Submit>}
    </Form>
  );
}

test("a ready form lets its submit button be pressed", () => {
  render(
    <Form onSubmit={() => {}}>
      <TextField name="name" label="Name" defaultValue="House" />
      <Submit pending={false}>Save</Submit>
    </Form>,
  );
  expect(button("Save").disabled).toBe(false);
});

test("pending disables the button", () => {
  render(
    <Form onSubmit={() => {}}>
      <TextField name="name" label="Name" defaultValue="House" />
      <Submit pending>Save</Submit>
    </Form>,
  );
  expect(button("Save").disabled).toBe(true);
});

test("blocked disables the button", () => {
  render(
    <Form onSubmit={() => {}}>
      <TextField name="name" label="Name" defaultValue="House" />
      <Submit pending={false} blocked>
        Save
      </Submit>
    </Form>,
  );
  expect(button("Save").disabled).toBe(true);
});

test("with needsChange it waits until a field changes", () => {
  render(
    <Form onSubmit={() => {}}>
      <TextField name="name" label="Name" defaultValue="House" />
      <Submit pending={false} needsChange>
        Save
      </Submit>
    </Form>,
  );
  expect(button("Save").disabled).toBe(true);
  fireEvent.input(screen.getByLabelText("Name"), {
    target: { value: "Home" },
  });
  expect(button("Save").disabled).toBe(false);
});

test.each([true, false])(
  "the button is enabled again after the parent's valid value replaces a refused one (Submit first: %s)",
  (submitFirst) => {
    render(<ControlledForm submitFirst={submitFirst} />);
    const input = screen.getByLabelText("Amount") as HTMLInputElement;
    expect(button("Save").disabled).toBe(false);
    fireEvent.change(input, { target: { value: "1,5" } });
    fireEvent.invalid(input);
    expect(input.validity.valid).toBe(false);
    expect(button("Save").disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Replace" }));
    expect(input.validity.valid).toBe(true);
    expect(button("Save").disabled).toBe(false);
  },
);

test("a danger submit is the danger button", () => {
  render(
    <Form onSubmit={() => {}}>
      <TextField name="name" label="Name" defaultValue="House" />
      <Submit pending={false} danger>
        Delete
      </Submit>
    </Form>,
  );
  expect(button("Delete").dataset.variant).toBe("danger");
});
