// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { InfoPopover } from "./InfoPopover";

afterEach(cleanup);

function renderIcon() {
  render(
    <InfoPopover label="How it adds up" title="How it adds up">
      <p>The change is the value today less the value then.</p>
    </InfoPopover>,
  );
}

test("it starts closed", () => {
  renderIcon();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(
    screen
      .getByRole("button", { name: "How it adds up" })
      .getAttribute("aria-expanded"),
  ).toBe("false");
});

test("a click opens its card, named by its title", () => {
  renderIcon();
  fireEvent.click(screen.getByRole("button", { name: "How it adds up" }));
  const dialog = screen.getByRole("dialog", { name: "How it adds up" });
  expect(dialog).toBeTruthy();
  expect(
    screen.getByText("The change is the value today less the value then."),
  ).toBeTruthy();
  expect(
    screen
      .getByRole("button", { name: "How it adds up" })
      .getAttribute("aria-expanded"),
  ).toBe("true");
});

test("a second click closes it", () => {
  renderIcon();
  const button = screen.getByRole("button", { name: "How it adds up" });
  fireEvent.click(button);
  fireEvent.click(button);
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("escape closes it and returns the focus to its button", () => {
  renderIcon();
  const button = screen.getByRole("button", { name: "How it adds up" });
  fireEvent.click(button);
  fireEvent.keyDown(document, { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(button);
});

test("a pointerdown on the page closes it", () => {
  renderIcon();
  fireEvent.click(screen.getByRole("button", { name: "How it adds up" }));
  fireEvent.pointerDown(document.body);
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("a pointerdown inside the card does not close it", () => {
  renderIcon();
  fireEvent.click(screen.getByRole("button", { name: "How it adds up" }));
  fireEvent.pointerDown(
    screen.getByText("The change is the value today less the value then."),
  );
  expect(screen.getByRole("dialog", { name: "How it adds up" })).toBeTruthy();
});

test("as a chip its name is the chip text", () => {
  render(
    <InfoPopover
      label="How it adds up"
      title="Not in net worth"
      chip="Not in net worth"
    >
      <p>Home leaves Vince out of your net worth.</p>
    </InfoPopover>,
  );
  const button = screen.getByRole("button", { name: "Not in net worth" });
  expect(button.getAttribute("data-variant")).toBe("chip");
});

test("as an icon its name is its label", () => {
  renderIcon();
  const button = screen.getByRole("button", { name: "How it adds up" });
  expect(button.getAttribute("data-variant")).toBe("icon");
});
