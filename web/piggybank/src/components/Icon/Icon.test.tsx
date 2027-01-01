// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { icons } from "#internal/icons";
import { Icon } from "./Icon";

afterEach(cleanup);

test("without a label, the svg is hidden from assistive tech", () => {
  const { container } = render(<Icon name="settings" />);
  const svg = container.querySelector("svg");
  expect(svg?.getAttribute("aria-hidden")).toBe("true");
  expect(svg?.getAttribute("role")).toBeNull();
});

test("with a label, it is an image with that name", () => {
  render(<Icon name="settings" label="Settings" />);
  const img = screen.getByRole("img", { name: "Settings" });
  expect(img.getAttribute("aria-label")).toBe("Settings");
});

test("icon-small sets its size variable", () => {
  const { container } = render(<Icon name="settings" size="icon-small" />);
  const svg = container.querySelector("svg") as SVGElement;
  expect(svg.style.width).toBe("var(--pb-size-icon-small)");
  expect(svg.style.height).toBe("var(--pb-size-icon-small)");
});

test("every registry entry is a set of paths that start with M", () => {
  for (const [name, paths] of Object.entries(icons)) {
    expect(paths.length, name).toBeGreaterThan(0);
    for (const d of paths) expect(d.startsWith("M"), name).toBe(true);
  }
});

test("a name with several paths renders one path each", () => {
  const { container } = render(<Icon name="more" />);
  expect(icons.more.length).toBeGreaterThan(1);
  expect(container.querySelectorAll("path").length).toBe(icons.more.length);
});
