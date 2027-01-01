// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { MoneyField } from "./MoneyField";

afterEach(cleanup);

const formatMessage = (example: string) =>
  `Enter an amount, such as ${example}.`;

test("the label names its input", () => {
  render(
    <MoneyField
      name="amount"
      label="Amount"
      locale="en-GB"
      formatMessage={formatMessage}
    />,
  );
  const input = screen.getByLabelText("Amount") as HTMLInputElement;
  expect(input.name).toBe("amount");
});

test("it takes a decimal in the locale's number format", () => {
  render(
    <MoneyField
      name="amount"
      label="Amount"
      locale="de-DE"
      formatMessage={formatMessage}
    />,
  );
  const input = screen.getByLabelText("Amount") as HTMLInputElement;
  expect(input.inputMode).toBe("decimal");
  expect(input.getAttribute("pattern")).toContain(",");
  expect(input.getAttribute("autocomplete")).toBe("off");
});

test("a value that is not the locale's decimal says the caller's message", () => {
  render(
    <MoneyField
      name="amount"
      label="Amount"
      locale="en-GB"
      formatMessage={formatMessage}
      defaultValue="1,5"
    />,
  );
  const input = screen.getByLabelText("Amount");
  fireEvent.blur(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Enter an amount, such as 12.50.").id).toBe(
    "field-amount-error",
  );
});

test("an error marks the field invalid and is its description", () => {
  render(
    <MoneyField
      name="amount"
      label="Amount"
      locale="en-GB"
      formatMessage={formatMessage}
      error="Enter an amount greater than zero."
    />,
  );
  const input = screen.getByLabelText("Amount");
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Enter an amount greater than zero.").id).toBe(
    "field-amount-error",
  );
});
