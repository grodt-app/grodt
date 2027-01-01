// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { TextField } from "../TextField/TextField";
import { Reveal } from "./Reveal";

afterEach(cleanup);

const reveal = () =>
  render(
    <Reveal label="Add a note">
      <TextField name="note" label="Note" />
    </Reveal>,
  );

test("the text button shows the label", () => {
  reveal();
  expect(screen.getByRole("button", { name: "Add a note" })).toBeTruthy();
  expect(screen.queryByLabelText("Note")).toBeNull();
});

test("a press replaces the button with its children and focuses the first field", () => {
  reveal();
  fireEvent.click(screen.getByRole("button", { name: "Add a note" }));
  expect(screen.queryByRole("button", { name: "Add a note" })).toBeNull();
  const field = screen.getByLabelText("Note");
  expect(document.activeElement).toBe(field);
});

test("a hidden field keeps the form's values while the children are closed", () => {
  render(
    <form aria-label="A form">
      <Reveal label="Add a note" hiddenField="note">
        <TextField name="note" label="Note" />
      </Reveal>
    </form>,
  );
  const form = screen.getByRole("form", { name: "A form" }) as HTMLFormElement;
  expect(new FormData(form).get("note")).toBe("");
});
