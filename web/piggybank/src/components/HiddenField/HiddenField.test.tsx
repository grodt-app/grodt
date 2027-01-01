// @vitest-environment happy-dom
import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { HiddenField } from "./HiddenField";

afterEach(cleanup);

test("is a hidden input named for the form, with its value", () => {
  const { container } = render(<HiddenField name="instrumentId" value="abc" />);
  const input = container.querySelector("input") as HTMLInputElement;
  expect(input.type).toBe("hidden");
  expect(input.name).toBe("instrumentId");
  expect(input.value).toBe("abc");
});
