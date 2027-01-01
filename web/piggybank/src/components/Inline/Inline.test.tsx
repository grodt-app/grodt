// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Inline } from "./Inline";

afterEach(cleanup);

/** The row is the parent of the text a test looks up. */
function rowOf(text: string) {
  return screen.getByText(text).parentElement as HTMLElement;
}

test("lays its children in a row", () => {
  render(
    <Inline>
      <span>A</span>
      <span>B</span>
    </Inline>,
  );
  expect(screen.getByText("A")).toBeDefined();
  expect(screen.getByText("B")).toBeDefined();
  expect(rowOf("A").style.gap).toBe("var(--pb-space-sm)");
});

test("justify=between spreads them to both ends", () => {
  render(
    <Inline justify="between">
      <span>A</span>
    </Inline>,
  );
  expect(rowOf("A").dataset.justify).toBe("between");
});

test("wrap marks the row as wrapping", () => {
  render(
    <Inline wrap>
      <span>A</span>
    </Inline>,
  );
  expect(rowOf("A").dataset.wrap).toBe("true");
});

test("even marks the row's children as sharing it", () => {
  render(
    <Inline even>
      <span>A</span>
    </Inline>,
  );
  expect(rowOf("A").dataset.even).toBe("true");
});
