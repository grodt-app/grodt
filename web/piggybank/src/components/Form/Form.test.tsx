// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { TextField } from "../TextField/TextField";
import { Form } from "./Form";

afterEach(cleanup);

test("the label names the form", () => {
  render(
    <Form onSubmit={() => {}} label="New portfolio">
      <TextField name="name" label="Name" />
    </Form>,
  );
  expect(screen.getByRole("form", { name: "New portfolio" })).toBeTruthy();
});

test("a submit hands its values and the form to onSubmit", () => {
  const onSubmit = vi.fn();
  const { container } = render(
    <Form onSubmit={onSubmit}>
      <TextField name="name" label="Name" defaultValue="House" />
    </Form>,
  );
  const form = container.querySelector("form") as HTMLFormElement;
  const prevented = fireEvent.submit(form) === false;
  expect(prevented).toBe(true);
  expect(onSubmit).toHaveBeenCalledTimes(1);
  const [data, submitted] = onSubmit.mock.calls[0];
  expect(data.get("name")).toBe("House");
  expect(submitted).toBe(form);
});

test("onChange follows the form's values as a field changes", () => {
  const onChange = vi.fn();
  render(
    <Form onSubmit={() => {}} onChange={onChange}>
      <TextField name="name" label="Name" defaultValue="House" />
    </Form>,
  );
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Home" },
  });
  expect(onChange).toHaveBeenCalledTimes(1);
  expect(onChange.mock.calls[0][0].get("name")).toBe("Home");
});

test("a form rendered with an error does not take the focus", () => {
  render(
    <Form onSubmit={() => {}} error={new Error("Taken")}>
      <TextField name="name" label="Name" defaultValue="House" />
      <TextField name="note" label="Note" defaultValue="" error="Too long" />
    </Form>,
  );
  expect(document.activeElement).toBe(document.body);
});

test("after an error arrives, the first invalid field has the focus", () => {
  const { rerender } = render(
    <Form onSubmit={() => {}}>
      <TextField name="name" label="Name" defaultValue="House" />
      <TextField name="note" label="Note" defaultValue="" />
    </Form>,
  );
  expect(document.activeElement).toBe(document.body);
  rerender(
    <Form onSubmit={() => {}} error={new Error("Too long")}>
      <TextField name="name" label="Name" defaultValue="House" />
      <TextField name="note" label="Note" defaultValue="" error="Too long" />
    </Form>,
  );
  expect(document.activeElement).toBe(screen.getByLabelText("Note"));
});

test("without focusFirst, nothing takes the focus", () => {
  render(
    <Form onSubmit={() => {}}>
      <TextField name="name" label="Name" defaultValue="House" />
    </Form>,
  );
  expect(document.activeElement).toBe(document.body);
});

test("with focusFirst, the first field takes the focus", () => {
  render(
    <Form onSubmit={() => {}} focusFirst>
      <TextField name="name" label="Name" defaultValue="House" />
    </Form>,
  );
  expect(document.activeElement).toBe(screen.getByLabelText("Name"));
});

test("noValidate turns off the browser's own field checks", () => {
  const { container } = render(
    <Form onSubmit={() => {}} noValidate>
      <TextField name="name" label="Name" required />
    </Form>,
  );
  expect((container.querySelector("form") as HTMLFormElement).noValidate).toBe(
    true,
  );
});
