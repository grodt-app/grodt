// @vitest-environment happy-dom
import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Tile } from "./Tile";

afterEach(cleanup);

test("is hidden from assistive tech and draws its icon", () => {
  const { container } = render(<Tile icon="deposit" />);
  const tile = container.firstElementChild as HTMLElement;
  expect(tile.getAttribute("aria-hidden")).toBe("true");
  expect(container.querySelectorAll("path").length).toBeGreaterThan(0);
});

test("holds a symbol's letters instead of an icon", () => {
  const { container } = render(<Tile text="VWCE" />);
  const tile = container.firstElementChild as HTMLElement;
  expect(tile.textContent).toBe("VWCE");
  expect(container.querySelectorAll("path")).toHaveLength(0);
});

test("size marks its root, default unless given", () => {
  const { container, unmount } = render(<Tile icon="deposit" />);
  expect((container.firstElementChild as HTMLElement).dataset.size).toBe(
    "default",
  );
  unmount();
  const small = render(<Tile icon="deposit" size="small" />);
  expect((small.container.firstElementChild as HTMLElement).dataset.size).toBe(
    "small",
  );
});
