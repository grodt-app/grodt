// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { SearchField } from "./SearchField";

afterEach(cleanup);

test("the label names its search input", () => {
  render(
    <SearchField
      label="Search instruments"
      value=""
      onChange={() => {}}
      placeholder="VWCE or a name"
      maxLength={100}
    />,
  );
  const input = screen.getByLabelText("Search instruments") as HTMLInputElement;
  expect(input.type).toBe("search");
  expect(input.placeholder).toBe("VWCE or a name");
  expect(input.maxLength).toBe(100);
});

test("typing gives the caller the new value", () => {
  const onChange = vi.fn();
  render(
    <SearchField label="Search instruments" value="" onChange={onChange} />,
  );
  fireEvent.change(screen.getByLabelText("Search instruments"), {
    target: { value: "VWCE" },
  });
  expect(onChange).toHaveBeenCalledWith("VWCE");
});
