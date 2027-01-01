// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Badge } from "./Badge";

afterEach(cleanup);

test("shows its text, not marked stale", () => {
  render(<Badge>Excluded from net worth</Badge>);
  const badge = screen.getByText("Excluded from net worth");
  expect(badge.tagName).toBe("SPAN");
  expect(badge.dataset.stale).toBe("false");
});

test("stale marks its root", () => {
  render(<Badge stale>Stale</Badge>);
  expect(screen.getByText("Stale").dataset.stale).toBe("true");
});
