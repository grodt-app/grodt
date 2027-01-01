// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Heading } from "./Heading";

afterEach(cleanup);

test("level 1 renders an h1", () => {
  render(<Heading level={1}>Portfolio</Heading>);
  const heading = screen.getByText("Portfolio");
  expect(heading.tagName).toBe("H1");
  expect(heading.dataset.level).toBe("1");
});

test("level 2 renders an h2", () => {
  render(<Heading level={2}>Holdings</Heading>);
  expect(screen.getByText("Holdings").tagName).toBe("H2");
});

test("level 3 renders an h3", () => {
  render(<Heading level={3}>Cash</Heading>);
  expect(screen.getByText("Cash").tagName).toBe("H3");
});

test("a label heading is a group's small muted title", () => {
  render(
    <Heading level={3} variant="label" tone="muted">
      Cash
    </Heading>,
  );
  const heading = screen.getByText("Cash");
  expect(heading.tagName).toBe("H3");
  expect(heading.dataset.variant).toBe("label");
  expect(heading.dataset.tone).toBe("muted");
});
