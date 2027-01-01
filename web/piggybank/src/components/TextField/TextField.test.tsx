// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { TextField } from "./TextField";

afterEach(cleanup);

test("the label names its input", () => {
  render(<TextField name="name" label="Name" />);
  const input = screen.getByLabelText("Name") as HTMLInputElement;
  expect(input.name).toBe("name");
});

test("the attributes it is given reach the input", () => {
  render(
    <TextField
      name="password"
      label="Password"
      type="password"
      autoComplete="current-password"
      autoCapitalize="none"
      spellCheck={false}
      placeholder="At least 12 characters"
      minLength={12}
      maxLength={72}
      required
    />,
  );
  const input = screen.getByLabelText("Password") as HTMLInputElement;
  expect(input.type).toBe("password");
  expect(input.autocomplete).toBe("current-password");
  expect(input.getAttribute("autocapitalize")).toBe("none");
  expect(input.getAttribute("spellcheck")).toBe("false");
  expect(input.placeholder).toBe("At least 12 characters");
  expect(input.minLength).toBe(12);
  expect(input.maxLength).toBe(72);
  expect(input.required).toBe(true);
});

test("a controlled field reads and writes its value", () => {
  const seen: string[] = [];
  render(
    <TextField
      name="name"
      label="Name"
      value="House"
      onChange={(value) => seen.push(value)}
    />,
  );
  const input = screen.getByLabelText("Name") as HTMLInputElement;
  expect(input.value).toBe("House");
  fireEvent.change(input, { target: { value: "Home" } });
  expect(seen).toEqual(["Home"]);
});

test("a date field is a date input in the language it is given", () => {
  render(
    <TextField
      name="date"
      label="Date"
      type="date"
      lang="de-DE"
      value="2026-11-20"
      onChange={() => {}}
    />,
  );
  const input = screen.getByLabelText("Date") as HTMLInputElement;
  expect(input.type).toBe("date");
  expect(input.getAttribute("lang")).toBe("de-DE");
  expect(input.value).toBe("2026-11-20");
});

test("an error marks the field invalid and is its description", () => {
  render(
    <TextField
      name="name"
      label="Name"
      hint="As on the statement"
      error="Choose a name"
    />,
  );
  const input = screen.getByLabelText("Name");
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(input.getAttribute("aria-describedby")).toBe(
    "field-name-hint field-name-error",
  );
  expect(screen.getByText("Choose a name").id).toBe("field-name-error");
  expect(screen.getByText("As on the statement").id).toBe("field-name-hint");
});

test("a refused value shows the browser's message once the field is left", () => {
  render(<TextField name="name" label="Name" defaultValue="House" />);
  const input = screen.getByLabelText("Name") as HTMLInputElement;
  input.setCustomValidity("Taken");
  fireEvent.blur(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(input.getAttribute("aria-describedby")).toBe("field-name-error");
  expect(screen.getByText("Taken").id).toBe("field-name-error");
  // The message the browser fired does not outlive the blur.
  expect(input.validity.valid).toBe(true);
});

test("an empty required field shows nothing when it is left", () => {
  render(<TextField name="name" label="Name" required />);
  const input = screen.getByLabelText("Name");
  fireEvent.blur(input);
  expect(input.getAttribute("aria-invalid")).toBeNull();
});

test("the message clears once the field is valid", () => {
  render(<TextField name="name" label="Name" defaultValue="House" />);
  const input = screen.getByLabelText("Name") as HTMLInputElement;
  input.setCustomValidity("Taken");
  fireEvent.blur(input);
  expect(screen.getByText("Taken")).toBeTruthy();
  fireEvent.input(input, { target: { value: "Home" } });
  expect(input.getAttribute("aria-invalid")).toBeNull();
  expect(screen.queryByText("Taken")).toBeNull();
});
