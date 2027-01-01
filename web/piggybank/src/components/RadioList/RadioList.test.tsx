// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { RadioList } from "./RadioList";

afterEach(cleanup);

const options: [string, string][] = [
  ["move", "Move them to another portfolio"],
  ["keep", "Keep them, with no portfolio"],
  ["delete", "Delete them"],
];

test("every option is a radio named by its label", () => {
  render(
    <RadioList
      legend="Its transactions"
      name="transactions"
      value="keep"
      options={options}
      onChange={() => {}}
    />,
  );
  for (const [, label] of options) {
    expect(screen.getByRole("radio", { name: label })).toBeTruthy();
  }
  expect(screen.getByText("Its transactions")).toBeTruthy();
});

test("the chosen option is the checked radio", () => {
  render(
    <RadioList
      legend="Its transactions"
      name="transactions"
      value="keep"
      options={options}
      onChange={() => {}}
    />,
  );
  expect(
    (
      screen.getByRole("radio", {
        name: "Keep them, with no portfolio",
      }) as HTMLInputElement
    ).checked,
  ).toBe(true);
  expect(
    (screen.getByRole("radio", { name: "Delete them" }) as HTMLInputElement)
      .checked,
  ).toBe(false);
});

test("choosing another option tells the caller", () => {
  const onChange = vi.fn();
  render(
    <RadioList
      legend="Its transactions"
      name="transactions"
      value="keep"
      options={options}
      onChange={onChange}
    />,
  );
  fireEvent.click(screen.getByRole("radio", { name: "Delete them" }));
  expect(onChange).toHaveBeenCalledWith("delete");
});

test("required makes the form ask for an answer", () => {
  render(
    <RadioList
      legend="Its transactions"
      name="transactions"
      value=""
      options={options}
      onChange={() => {}}
      required
    />,
  );
  expect(
    (screen.getByRole("radio", { name: "Delete them" }) as HTMLInputElement)
      .required,
  ).toBe(true);
});

test("the error is the group's description", () => {
  render(
    <RadioList
      legend="Its transactions"
      name="transactions"
      value=""
      options={options}
      onChange={() => {}}
      error="Choose what becomes of the transactions."
    />,
  );
  const group = screen.getByRole("group", { name: "Its transactions" });
  const description = document.getElementById(
    group.getAttribute("aria-describedby") ?? "",
  );
  expect(description?.textContent).toBe(
    "Choose what becomes of the transactions.",
  );
});
