// @vitest-environment happy-dom
import { render, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { VisuallyHidden } from "./VisuallyHidden";

test("keeps its text in the document, for a screen reader", () => {
  render(<VisuallyHidden>Saving</VisuallyHidden>);
  expect(screen.getByText("Saving")).toBeDefined();
});

test("with a role it is announced when it appears", () => {
  render(
    <VisuallyHidden role="status">Moved to position 1 of 2.</VisuallyHidden>,
  );
  expect(screen.getByRole("status").textContent).toBe(
    "Moved to position 1 of 2.",
  );
});
