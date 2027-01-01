// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Group } from "./Group";

afterEach(cleanup);

test("shows its title above the card and its note under it", () => {
  const { container } = render(
    <Group title="Settings" note="These apply to every portfolio.">
      <span>Row</span>
    </Group>,
  );
  expect(screen.getByText("Settings").tagName).toBe("P");
  expect(screen.getByText("These apply to every portfolio.").tagName).toBe("P");
  expect(container.textContent).toContain("Row");
});

test("without a title or note, it is only the card", () => {
  const { container } = render(
    <Group>
      <span>Row</span>
    </Group>,
  );
  expect(container.querySelectorAll("p")).toHaveLength(0);
});

test("keeps its title, card and note in one element", () => {
  const { container } = render(
    <Group title="Settings" note="These apply to every portfolio.">
      <span>Row</span>
    </Group>,
  );
  expect(container.children).toHaveLength(1);
  const group = container.children[0];
  expect(group.textContent).toContain("Settings");
  expect(group.textContent).toContain("Row");
  expect(group.textContent).toContain("These apply to every portfolio.");
});
