// @vitest-environment node
import { expect, test } from "vitest";
import { describedBy, fieldMessage } from "./validity";

test("the form's error wins over the browser's message, or none shows", () => {
  expect(fieldMessage("Choose a name", "Taken")).toBe("Choose a name");
  expect(fieldMessage(undefined, "Taken")).toBe("Taken");
  expect(fieldMessage(undefined, "")).toBeUndefined();
  expect(fieldMessage()).toBeUndefined();
});

test("a field is described by its hint and its message, whichever it has", () => {
  expect(describedBy("field-name", "As on the statement", "Taken")).toBe(
    "field-name-hint field-name-error",
  );
  expect(describedBy("field-name", "As on the statement")).toBe(
    "field-name-hint",
  );
  expect(describedBy("field-name", undefined, "Taken")).toBe(
    "field-name-error",
  );
  expect(describedBy("field-name")).toBeUndefined();
});
