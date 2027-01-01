// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { IconButton } from "./IconButton";

afterEach(cleanup);

test("its accessible name is its label, and it presses", () => {
  const onPress = vi.fn();
  render(<IconButton icon="close" label="Close" onPress={onPress} />);
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("an icon button's label is also its tooltip", () => {
  render(<IconButton icon="close" label="Close" />);
  expect(
    screen.getByRole("button", { name: "Close" }).getAttribute("title"),
  ).toBe("Close");
});

test("with a destination it is a link", () => {
  renderWithProvider(
    <IconButton icon="settings" label="Settings" to="/settings" />,
  );
  const link = screen.getByRole("link", { name: "Settings" });
  expect(link.getAttribute("href")).toBe("/settings");
  expect(link.getAttribute("title")).toBe("Settings");
});

test("tone marks its root", () => {
  render(<IconButton icon="close" label="Close" tone="muted" />);
  expect(screen.getByRole("button", { name: "Close" }).dataset.tone).toBe(
    "muted",
  );
});

test("expanded says whether it opened something", () => {
  render(<IconButton icon="more" label="More" expanded />);
  expect(
    screen.getByRole("button", { name: "More" }).getAttribute("aria-expanded"),
  ).toBe("true");
});

test("disabled disables the button", () => {
  render(<IconButton icon="chevron-up" label="Move up" disabled />);
  expect(
    (screen.getByRole("button", { name: "Move up" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});
