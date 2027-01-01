// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { TextField } from "../TextField/TextField";
import { FieldGroup } from "./FieldGroup";

afterEach(cleanup);

test("its legend names the group and its note sits above the fields", () => {
  render(
    <FieldGroup title="Example API" note="Now: none a minute.">
      <TextField name="perMinute" label="Requests a minute" />
    </FieldGroup>,
  );
  expect(screen.getByRole("group", { name: "Example API" })).toBeTruthy();
  expect(screen.getByText("Now: none a minute.")).toBeTruthy();
  expect(screen.getByLabelText("Requests a minute")).toBeTruthy();
});

test("without a note it is only the legend and the fields", () => {
  const { container } = render(
    <FieldGroup title="Example API">
      <TextField name="perMinute" label="Requests a minute" />
    </FieldGroup>,
  );
  expect(container.querySelectorAll("p")).toHaveLength(0);
});
