// @vitest-environment happy-dom
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { Button } from "../Button/Button";
import { LastNext } from "./LastNext";

afterEach(cleanup);

test("it shows its two facts, a danger line, its notes and its action", () => {
  renderWithProvider(
    <LastNext
      label="Backups"
      items={[
        {
          label: "Last backup",
          value: "Today, 03:30",
          line: "Stored in 2 locations",
        },
        {
          label: "Next backup",
          value: "Tomorrow, 03:30",
          line: "The last one failed",
          lineTone: "danger",
        },
      ]}
      notes={[{ text: "Kept for 7 days" }]}
      action={<Button>Back up now</Button>}
    />,
  );
  expect(screen.getByText("Last backup")).toBeTruthy();
  expect(screen.getByText("Today, 03:30")).toBeTruthy();
  expect(screen.getByText("Next backup")).toBeTruthy();
  expect(screen.getByText("Tomorrow, 03:30")).toBeTruthy();
  expect(screen.getByText("The last one failed").dataset.tone).toBe("danger");
  expect(screen.getByText("Kept for 7 days")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Back up now" })).toBeTruthy();
});

test("a busy fact shows a spinner before its value", () => {
  renderWithProvider(
    <LastNext
      label="Backups"
      items={[
        { label: "Last backup", value: "Today, 03:30" },
        { label: "Next backup", value: "In a moment", busy: true },
      ]}
    />,
  );
  expect(screen.getByRole("status", { name: "Loading" })).toBeTruthy();
});
