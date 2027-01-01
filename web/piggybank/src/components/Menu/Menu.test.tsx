// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { Menu } from "./Menu";

afterEach(cleanup);

test("the more button opens its actions", () => {
  renderWithProvider(
    <Menu items={[{ label: "Archive", onSelect: () => {} }]} />,
  );
  expect(screen.queryByRole("button", { name: "Archive" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  expect(screen.getByRole("button", { name: "Archive" })).toBeTruthy();
});

test("choosing an action closes the menu and then selects it", () => {
  const onSelect = vi.fn();
  renderWithProvider(<Menu items={[{ label: "Archive", onSelect }]} />);
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  fireEvent.click(screen.getByRole("button", { name: "Archive" }));
  expect(onSelect).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole("button", { name: "Archive" })).toBeNull();
});

test("escape closes the menu and returns the focus to its button", () => {
  renderWithProvider(
    <Menu items={[{ label: "Archive", onSelect: () => {} }]} />,
  );
  const more = screen.getByRole("button", { name: "More" });
  fireEvent.click(more);
  fireEvent.keyDown(document, { key: "Escape" });
  expect(screen.queryByRole("button", { name: "Archive" })).toBeNull();
  expect(document.activeElement).toBe(more);
});

test("a danger action is marked with its tone", () => {
  renderWithProvider(
    <Menu items={[{ label: "Delete", tone: "danger", onSelect: () => {} }]} />,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  expect(screen.getByRole("button", { name: "Delete" }).dataset.tone).toBe(
    "danger",
  );
});

test("its button can carry another icon and name", () => {
  renderWithProvider(
    <Menu
      icon="sort"
      label="Sort: Value, high to low"
      items={[{ label: "Value", onSelect: () => {} }]}
    />,
  );
  expect(
    screen.getByRole("button", { name: "Sort: Value, high to low" }),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: "More" })).toBeNull();
});

test("a title heads its items", () => {
  renderWithProvider(
    <Menu title="Sort by" items={[{ label: "Value", onSelect: () => {} }]} />,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  expect(screen.getByText("Sort by")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Sort by" })).toBeNull();
});

test("a checked item is a menu radio with its state", () => {
  renderWithProvider(
    <Menu
      items={[
        { label: "Value", checked: true, onSelect: () => {} },
        { label: "Gain", checked: false, onSelect: () => {} },
        { label: "Name", checked: false, onSelect: () => {} },
      ]}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  expect(screen.getAllByRole("menuitemradio")).toHaveLength(3);
  expect(
    screen
      .getByRole("menuitemradio", { name: "Value" })
      .getAttribute("aria-checked"),
  ).toBe("true");
  expect(
    screen
      .getByRole("menuitemradio", { name: "Gain" })
      .getAttribute("aria-checked"),
  ).toBe("false");
});

test("an item's end icon is named for a screen reader", () => {
  renderWithProvider(
    <Menu
      items={[
        {
          label: "Value",
          checked: true,
          end: { icon: "arrow-down", label: "High to low" },
          onSelect: () => {},
        },
      ]}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  const end = screen.getByRole("img", { name: "High to low" });
  const item = screen.getByText("Value").closest("button");
  expect(item?.contains(end)).toBe(true);
});

test("choosing a chosen item closes the menu and selects it", () => {
  const onSelect = vi.fn();
  renderWithProvider(
    <Menu items={[{ label: "Value", checked: true, onSelect }]} />,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  fireEvent.click(screen.getByRole("menuitemradio", { name: "Value" }));
  expect(onSelect).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole("menuitemradio", { name: "Value" })).toBeNull();
});

test("choosing an action with the pointer leaves its button focused and marked", () => {
  renderWithProvider(
    <Menu items={[{ label: "Archive", onSelect: () => {} }]} />,
  );
  const more = screen.getByRole("button", { name: "More" });
  fireEvent.click(more);
  const item = screen.getByRole("button", { name: "Archive" });
  fireEvent.pointerDown(item);
  fireEvent.click(item);
  expect(document.activeElement).toBe(more);
  expect(more.dataset.pointer).toBe("true");
});

test("choosing an action with the keyboard leaves its button focused and unmarked", () => {
  renderWithProvider(
    <Menu items={[{ label: "Archive", onSelect: () => {} }]} />,
  );
  const more = screen.getByRole("button", { name: "More" });
  fireEvent.click(more);
  const item = screen.getByRole("button", { name: "Archive" });
  fireEvent.keyDown(item, { key: "Enter" });
  fireEvent.click(item);
  expect(document.activeElement).toBe(more);
  expect(more.dataset.pointer).toBeUndefined();
});
