// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Notice } from "./Notice";

afterEach(cleanup);

test("the default tone is a status", () => {
  render(<Notice>Saved.</Notice>);
  expect(screen.getByRole("status").textContent).toBe("Saved.");
});

test("the error tone is an alert in the danger colour", () => {
  render(<Notice tone="error">Could not save.</Notice>);
  expect(screen.getByRole("alert").textContent).toBe("Could not save.");
  expect(screen.getByText("Could not save.").dataset.tone).toBe("danger");
});
