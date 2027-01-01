// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, test } from "vitest";
import { Text } from "../Text/Text";
import { AmountField } from "./AmountField";

afterEach(cleanup);

const formatMessage = (example: string) =>
  `Enter an amount, such as ${example}.`;
const currency = <Text variant="body-strong">EUR</Text>;

function ControlledAmount({
  initial = "1,5",
  next = "12.50",
}: {
  initial?: string;
  next?: string;
}) {
  const [value, setValue] = useState(initial);
  return (
    <>
      <button type="button" onClick={() => setValue(next)}>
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
    </>
  );
}

test("the label names its input, whose placeholder is zero", () => {
  render(
    <AmountField
      name="amount"
      label="Amount"
      locale="en-GB"
      formatMessage={formatMessage}
      currency={currency}
    />,
  );
  const input = screen.getByLabelText("Amount") as HTMLInputElement;
  expect(input.name).toBe("amount");
  expect(input.placeholder).toBe("0");
  expect(input.inputMode).toBe("decimal");
  expect(screen.getByText("EUR")).toBeTruthy();
});

test("a refused controlled value's message clears when the parent replaces it with a valid one", () => {
  render(<ControlledAmount />);
  const input = screen.getByLabelText("Amount") as HTMLInputElement;
  fireEvent.blur(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Enter an amount, such as 12.50.")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Replace" }));
  expect(input.validity.valid).toBe(true);
  expect(screen.queryByText("Enter an amount, such as 12.50.")).toBeNull();
  expect(input.getAttribute("aria-invalid")).toBeNull();
});

test("a controlled field reads and writes its value", () => {
  const seen: string[] = [];
  render(
    <AmountField
      name="amount"
      label="Amount"
      value="12.50"
      onChange={(value) => seen.push(value)}
      locale="en-GB"
      formatMessage={formatMessage}
      currency={currency}
    />,
  );
  const input = screen.getByLabelText("Amount") as HTMLInputElement;
  expect(input.value).toBe("12.50");
  fireEvent.change(input, { target: { value: "20.00" } });
  expect(seen).toEqual(["20.00"]);
});

test("a value that is not the locale's decimal says the caller's message", () => {
  render(
    <AmountField
      name="amount"
      label="Amount"
      locale="en-GB"
      formatMessage={formatMessage}
      defaultValue="1,5"
      currency={currency}
    />,
  );
  const input = screen.getByLabelText("Amount");
  fireEvent.blur(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Enter an amount, such as 12.50.").id).toBe(
    "field-amount-error",
  );
});

test("an error marks the input invalid and is its description", () => {
  render(
    <AmountField
      name="amount"
      label="Amount"
      locale="en-GB"
      formatMessage={formatMessage}
      error="Enter an amount greater than zero."
      currency={currency}
    />,
  );
  const input = screen.getByLabelText("Amount");
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Enter an amount greater than zero.").id).toBe(
    "field-amount-error",
  );
});
