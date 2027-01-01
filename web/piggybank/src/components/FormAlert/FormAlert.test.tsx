// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { FormAlert } from "./FormAlert";

afterEach(cleanup);

test("a message is an alert", () => {
  render(<FormAlert message="That name is taken." />);
  expect(screen.getByRole("alert").textContent).toBe("That name is taken.");
});

test("without a message it shows nothing", () => {
  const { container } = render(<FormAlert />);
  expect(container.innerHTML).toBe("");
});
