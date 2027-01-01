// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { useLabels } from "#internal/context";
import { renderWithProvider } from "../../test-utils";

afterEach(cleanup);

/** A tiny consumer, so the test shows what a component below the provider reads. */
function Labels() {
  const labels = useLabels();
  return <span>{labels.back}</span>;
}

test("useLabels outside a provider throws", () => {
  expect(() => render(<Labels />)).toThrow(
    "PiggyBank components need a PiggyBankProvider above them.",
  );
});

test("inside a provider, its labels reach the component", () => {
  renderWithProvider(<Labels />);
  expect(screen.getByText("Back")).toBeDefined();
});
