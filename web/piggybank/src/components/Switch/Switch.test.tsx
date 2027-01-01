// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { Switch } from "./Switch";

afterEach(cleanup);

test("is a switch named by its label, on when checked", () => {
  render(<Switch checked onChange={() => {}} label="Count in net worth" />);
  const control = screen.getByRole("switch", {
    name: "Count in net worth",
  }) as HTMLInputElement;
  expect(control.checked).toBe(true);
});

test("onChange(true) on a click, and not while disabled", () => {
  const onChange = vi.fn();
  const { unmount } = render(
    <Switch checked={false} onChange={onChange} label="Count in net worth" />,
  );
  fireEvent.click(screen.getByRole("switch", { name: "Count in net worth" }));
  expect(onChange).toHaveBeenCalledWith(true);
  unmount();
  render(
    <Switch
      checked={false}
      onChange={onChange}
      label="Count in net worth"
      disabled
    />,
  );
  fireEvent.click(screen.getByRole("switch", { name: "Count in net worth" }));
  expect(onChange).toHaveBeenCalledTimes(1);
});

test("a named switch is in its form's data when on, and absent when off", () => {
  render(
    <form aria-label="Settings">
      <Switch
        name="on"
        checked
        onChange={() => {}}
        label="Store backups here"
      />
      <Switch
        name="off"
        checked={false}
        onChange={() => {}}
        label="Count in net worth"
      />
    </form>,
  );
  const form = screen.getByRole("form", {
    name: "Settings",
  }) as HTMLFormElement;
  expect(new FormData(form).get("on")).toBe("on");
  expect(new FormData(form).get("off")).toBeNull();
});

test("describedBy points at the text that describes it", () => {
  render(
    <>
      <Switch
        checked
        onChange={() => {}}
        label="Count in net worth"
        describedBy="net-worth-hint"
      />
      <p id="net-worth-hint">Left out of the totals.</p>
    </>,
  );
  const control = screen.getByRole("switch", { name: "Count in net worth" });
  const description = document.getElementById(
    control.getAttribute("aria-describedby") ?? "",
  );
  expect(description?.textContent).toBe("Left out of the totals.");
});
