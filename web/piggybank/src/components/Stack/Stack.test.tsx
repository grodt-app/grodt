// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Stack } from "./Stack";

afterEach(cleanup);

/** The stack is the parent of the text a test looks up. */
function stackOf(text: string) {
  return screen.getByText(text).parentElement as HTMLElement;
}

test("renders its children", () => {
  render(
    <Stack>
      <span>First</span>
      <span>Second</span>
    </Stack>,
  );
  expect(screen.getByText("First")).toBeDefined();
  expect(screen.getByText("Second")).toBeDefined();
});

test("stacks them with the md space by default", () => {
  render(
    <Stack>
      <span>First</span>
    </Stack>,
  );
  expect(stackOf("First").style.gap).toBe("var(--pb-space-md)");
  expect(stackOf("First").dataset.align).toBe("stretch");
});

test("gap=lg sets the lg space", () => {
  render(
    <Stack gap="lg">
      <span>First</span>
    </Stack>,
  );
  expect(stackOf("First").style.gap).toBe("var(--pb-space-lg)");
});
