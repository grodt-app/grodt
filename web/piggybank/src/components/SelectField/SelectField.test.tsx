// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { SelectField } from "./SelectField";

afterEach(cleanup);

const options: [string, string][] = [
  ["week", "Every week"],
  ["day", "Every day"],
];

test("the label names its select, which holds its options", () => {
  render(<SelectField name="schedule" label="Schedule" options={options} />);
  const select = screen.getByLabelText("Schedule") as HTMLSelectElement;
  expect(select.name).toBe("schedule");
  expect(
    [...select.options].map((option) => [option.value, option.text]),
  ).toEqual(options);
});

test("a controlled select reads and writes its value", () => {
  const seen: string[] = [];
  render(
    <SelectField
      name="schedule"
      label="Schedule"
      options={options}
      value="week"
      onChange={(value) => seen.push(value)}
    />,
  );
  const select = screen.getByLabelText("Schedule") as HTMLSelectElement;
  expect(select.value).toBe("week");
  fireEvent.change(select, { target: { value: "day" } });
  expect(seen).toEqual(["day"]);
});

test("an error marks the select invalid and is its description", () => {
  render(
    <SelectField
      name="schedule"
      label="Schedule"
      options={options}
      error="Choose a schedule"
    />,
  );
  const select = screen.getByLabelText("Schedule");
  expect(select.getAttribute("aria-invalid")).toBe("true");
  expect(select.getAttribute("aria-describedby")).toBe("field-schedule-error");
});

test.each(["default", "pill"] as const)(
  "a pointer press marks the %s select, cleared by a key press or leaving",
  (variant) => {
    render(
      <SelectField
        name="schedule"
        label="Schedule"
        options={options}
        variant={variant}
      />,
    );
    const select = screen.getByLabelText("Schedule");
    fireEvent.pointerDown(select);
    expect(select.hasAttribute("data-pointer")).toBe(true);
    fireEvent.keyDown(select, { key: "ArrowDown" });
    expect(select.hasAttribute("data-pointer")).toBe(false);
    fireEvent.pointerDown(select);
    expect(select.hasAttribute("data-pointer")).toBe(true);
    fireEvent.blur(select);
    expect(select.hasAttribute("data-pointer")).toBe(false);
  },
);

test.each(["default", "pill"] as const)(
  "a %s select pressed without focus loses its mark by pointerup, pointercancel or Tab's keyup",
  (variant) => {
    render(
      <SelectField
        name="schedule"
        label="Schedule"
        options={options}
        variant={variant}
      />,
    );
    const select = screen.getByLabelText("Schedule");
    fireEvent.pointerDown(select);
    fireEvent.pointerUp(select);
    expect(select.hasAttribute("data-pointer")).toBe(false);
    fireEvent.pointerDown(select);
    fireEvent.pointerCancel(select);
    expect(select.hasAttribute("data-pointer")).toBe(false);
    fireEvent.pointerDown(select);
    fireEvent.focus(select);
    fireEvent.keyUp(select, { key: "Tab" });
    expect(select.hasAttribute("data-pointer")).toBe(false);
  },
);

test.each(["default", "pill"] as const)(
  "a %s select press that focuses keeps its mark until a key or blur",
  (variant) => {
    render(
      <SelectField
        name="schedule"
        label="Schedule"
        options={options}
        variant={variant}
      />,
    );
    const select = screen.getByLabelText("Schedule");
    select.focus();
    fireEvent.pointerDown(select);
    fireEvent.pointerUp(select);
    expect(select.hasAttribute("data-pointer")).toBe(true);
    fireEvent.keyUp(select, { key: "ArrowDown" });
    expect(select.hasAttribute("data-pointer")).toBe(false);
    select.focus();
    fireEvent.pointerDown(select);
    fireEvent.pointerUp(select);
    expect(select.hasAttribute("data-pointer")).toBe(true);
    fireEvent.blur(select);
    expect(select.hasAttribute("data-pointer")).toBe(false);
  },
);

test.each(["default", "pill"] as const)(
  "a %s select draws its own chevron",
  (variant) => {
    render(
      <SelectField
        name="schedule"
        label="Schedule"
        options={options}
        variant={variant}
      />,
    );
    const select = screen.getByLabelText("Schedule");
    const parent = select.parentElement as HTMLElement;
    expect(parent.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
    expect(parent.textContent).not.toContain("Schedule");
  },
);

test("the pill variant keeps its label for a screen reader", () => {
  render(
    <SelectField
      name="currency"
      label="Currency"
      options={options}
      variant="pill"
    />,
  );
  const select = screen.getByLabelText("Currency") as HTMLSelectElement;
  expect(select.name).toBe("currency");
  expect(screen.getByText("Currency").tagName).toBe("LABEL");
});
