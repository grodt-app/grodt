// @vitest-environment happy-dom
import { fireEvent } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { returnFocus } from "./pointerFocus";

afterEach(() => {
  document.body.innerHTML = "";
});

function button() {
  const element = document.createElement("button");
  document.body.append(element);
  return element;
}

// The first test runs before any other call of returnFocus, so it fails if the listeners are added lazily.
test("after a pointer press returnFocus focuses the button marked data-pointer", () => {
  const element = button();
  fireEvent.pointerDown(document);
  returnFocus(element);
  expect(document.activeElement).toBe(element);
  expect(element.dataset.pointer).toBe("true");
});

test("a blur removes the data-pointer mark", () => {
  const element = button();
  fireEvent.pointerDown(document);
  returnFocus(element);
  fireEvent.blur(element);
  expect(element.dataset.pointer).toBeUndefined();
});

test("after a key press returnFocus focuses the button with no mark", () => {
  const element = button();
  fireEvent.keyDown(document, { key: "Tab" });
  returnFocus(element);
  expect(document.activeElement).toBe(element);
  expect(element.dataset.pointer).toBeUndefined();
});

test("returnFocus does nothing for null", () => {
  const element = button();
  element.focus();
  returnFocus(null);
  expect(document.activeElement).toBe(element);
});
