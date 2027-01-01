// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { BulletList } from "./BulletList";

afterEach(cleanup);

test("each item is a list item with its text", () => {
  render(<BulletList items={["Settings: apiKey", "Jobs: nightly"]} />);
  const items = screen.getAllByRole("listitem");
  expect(items).toHaveLength(2);
  expect(items[0].textContent).toBe("Settings: apiKey");
  expect(items[1].textContent).toBe("Jobs: nightly");
});

test("an empty list says nothing", () => {
  render(<BulletList items={[]} />);
  expect(screen.queryAllByRole("listitem")).toHaveLength(0);
});
