// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { SegmentedControl } from "./SegmentedControl";

afterEach(cleanup);

const options: [string, string][] = [
  ["week", "Week"],
  ["month", "Month"],
  ["year", "Year"],
];

test("every option is a radio named by its label", () => {
  render(
    <SegmentedControl
      legend="Period"
      name="period"
      value="month"
      options={options}
      onChange={() => {}}
    />,
  );
  for (const [, label] of options) {
    expect(screen.getByRole("radio", { name: label })).toBeTruthy();
  }
  expect(screen.getByText("Period")).toBeTruthy();
});

test("the chosen option is the checked radio", () => {
  render(
    <SegmentedControl
      legend="Period"
      name="period"
      value="month"
      options={options}
      onChange={() => {}}
    />,
  );
  expect(
    (screen.getByRole("radio", { name: "Month" }) as HTMLInputElement).checked,
  ).toBe(true);
  expect(
    (screen.getByRole("radio", { name: "Week" }) as HTMLInputElement).checked,
  ).toBe(false);
});

test("choosing another option tells the caller", () => {
  const onChange = vi.fn();
  render(
    <SegmentedControl
      legend="Period"
      name="period"
      value="month"
      options={options}
      onChange={onChange}
    />,
  );
  fireEvent.click(screen.getByRole("radio", { name: "Year" }));
  expect(onChange).toHaveBeenCalledWith("year");
});

test("no chip renders an svg", () => {
  const { container } = render(
    <SegmentedControl
      legend="Period"
      name="period"
      value="month"
      options={options}
      onChange={() => {}}
    />,
  );
  expect(container.querySelectorAll("fieldset svg")).toHaveLength(0);
});

test("fill spreads the chips across its row", () => {
  const { container } = render(
    <SegmentedControl
      legend="Period"
      name="period"
      value="month"
      options={options}
      onChange={() => {}}
      fill
    />,
  );
  expect(container.querySelector("fieldset")?.getAttribute("data-fill")).toBe(
    "true",
  );
});

test("it has no variant", () => {
  const { container } = render(
    <SegmentedControl
      legend="Period"
      name="period"
      value="month"
      options={options}
      onChange={() => {}}
    />,
  );
  expect(
    container.querySelector("fieldset")?.hasAttribute("data-variant"),
  ).toBe(false);
});

test("choosing an option scrolls it into view", () => {
  const scrollIntoView = vi.fn();
  const proto = HTMLElement.prototype as HTMLElement & {
    scrollIntoView?: typeof scrollIntoView;
  };
  const original = proto.scrollIntoView;
  proto.scrollIntoView = scrollIntoView;
  try {
    const onChange = vi.fn();
    render(
      <SegmentedControl
        legend="Period"
        name="period"
        value="month"
        options={options}
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByRole("radio", { name: "Year" }));
    expect(scrollIntoView).toHaveBeenCalledTimes(1);
    expect(scrollIntoView).toHaveBeenCalledWith({
      block: "nearest",
      inline: "nearest",
    });
    const scrolled = scrollIntoView.mock.instances[0] as HTMLElement;
    expect(scrolled.textContent).toBe("Year");
    expect(onChange).toHaveBeenCalledWith("year");
  } finally {
    proto.scrollIntoView = original;
  }
});
