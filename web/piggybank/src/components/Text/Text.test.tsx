// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { createRef } from "react";
import { afterEach, expect, test } from "vitest";
import { Text } from "./Text";

afterEach(cleanup);

test("renders a paragraph by default", () => {
  render(<Text>Cash</Text>);
  const text = screen.getByText("Cash");
  expect(text.tagName).toBe("P");
  expect(text.dataset.variant).toBe("body");
  expect(text.dataset.tone).toBe("default");
});

test("inline renders a span, with its variant and tone", () => {
  render(
    <Text inline variant="label" tone="muted">
      Cash
    </Text>,
  );
  const text = screen.getByText("Cash");
  expect(text.tagName).toBe("SPAN");
  expect(text.dataset.variant).toBe("label");
  expect(text.dataset.tone).toBe("muted");
});

test("truncate and preserveLines mark the text", () => {
  render(
    <Text truncate preserveLines>
      Cash
    </Text>,
  );
  const text = screen.getByText("Cash");
  expect(text.dataset.truncate).toBe("true");
  expect(text.dataset.preserveLines).toBe("true");
});

test("a role is spoken as it appears", () => {
  render(<Text role="status">Saved.</Text>);
  expect(screen.getByRole("status").textContent).toBe("Saved.");
});

test("its ref reaches its element", () => {
  const ref = createRef<HTMLElement>();
  render(<Text ref={ref}>Cash</Text>);
  expect(ref.current?.tagName).toBe("P");
});
