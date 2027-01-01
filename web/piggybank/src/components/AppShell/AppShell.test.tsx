// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { Text } from "../Text/Text";
import { AppShell, type AppShellTab } from "./AppShell";

afterEach(cleanup);

const tabs: AppShellTab[] = [
  { to: "/", label: "Home", icon: "home", current: true },
  { to: "/settings", label: "Settings", icon: "settings", current: false },
];

function renderShell(navigate = () => {}, wide = false, collapsed = false) {
  const onToggleCollapsed = vi.fn();
  const { container } = renderWithProvider(
    <AppShell
      navLabel="Navigation"
      tabs={tabs}
      collapsed={collapsed}
      onToggleCollapsed={onToggleCollapsed}
      collapseLabel="Collapse"
      expandLabel="Expand"
      wide={wide}
    >
      <Text>Portfolio</Text>
    </AppShell>,
    { navigate },
  );
  return { onToggleCollapsed, container };
}

test("its navigation is named", () => {
  renderShell();
  expect(screen.getByRole("navigation", { name: "Navigation" })).toBeTruthy();
});

test("each tab is a link, and the current one says so", () => {
  renderShell();
  expect(screen.getByRole("link", { name: "Home" }).getAttribute("href")).toBe(
    "/",
  );
  expect(
    screen.getByRole("link", { name: "Settings" }).getAttribute("href"),
  ).toBe("/settings");
  expect(
    screen.getByRole("link", { name: "Home" }).getAttribute("aria-current"),
  ).toBe("page");
  expect(
    screen.getByRole("link", { name: "Settings" }).getAttribute("aria-current"),
  ).toBeNull();
});

test("a plain click navigates through the provider", () => {
  const navigate = vi.fn();
  renderShell(navigate);
  fireEvent.click(screen.getByRole("link", { name: "Settings" }));
  expect(navigate).toHaveBeenCalledWith("/settings");
});

test("the collapse button says whether it is expanded and toggles", () => {
  const { onToggleCollapsed } = renderShell();
  const button = screen.getByRole("button", { name: "Collapse" });
  expect(button.getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(button);
  expect(onToggleCollapsed).toHaveBeenCalledTimes(1);
});

test("the collapse button shows only its icon", () => {
  renderShell();
  expect(screen.getByRole("button", { name: "Collapse" }).textContent).toBe("");
  cleanup();
  renderShell(() => {}, false, true);
  expect(screen.getByRole("button", { name: "Expand" }).textContent).toBe("");
});

test("the [ key toggles", () => {
  const { onToggleCollapsed } = renderShell();
  fireEvent.keyDown(window, { key: "[" });
  expect(onToggleCollapsed).toHaveBeenCalledTimes(1);
});

test("the [ key is ignored in a text field", () => {
  const { onToggleCollapsed } = renderShell();
  const input = document.createElement("input");
  document.body.appendChild(input);
  fireEvent.keyDown(input, { key: "[" });
  expect(onToggleCollapsed).not.toHaveBeenCalled();
  input.remove();
});

test("the [ key with ctrl is ignored", () => {
  const { onToggleCollapsed } = renderShell();
  fireEvent.keyDown(window, { key: "[", ctrlKey: true });
  expect(onToggleCollapsed).not.toHaveBeenCalled();
});

test("the listener is removed on unmount", () => {
  const { onToggleCollapsed } = renderShell();
  cleanup();
  fireEvent.keyDown(window, { key: "[" });
  expect(onToggleCollapsed).not.toHaveBeenCalled();
});

test("its main holds the screen", () => {
  renderShell();
  expect(screen.getByRole("main").textContent).toBe("Portfolio");
});

test("wide widens the main column", () => {
  renderShell(() => {}, true);
  expect(screen.getByRole("main").getAttribute("data-wide")).toBe("true");
});

test("by default the main column is not wide", () => {
  renderShell();
  expect(screen.getByRole("main").hasAttribute("data-wide")).toBe(false);
});
