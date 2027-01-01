// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { ChangeLine, type ChangeLineProps } from "./ChangeLine";

afterEach(cleanup);

function line(props: Partial<ChangeLineProps> = {}) {
  return render(
    <ChangeLine
      change={{ text: "+€10.00", direction: "up" }}
      return={{ text: "+10.0%", direction: "up" }}
      words="past month"
      changeLabel="Change"
      returnLabel="Return"
      {...props}
    />,
  );
}

test("it shows the change, the return in brackets and the words", () => {
  line();
  expect(screen.getByText("Change")).toBeTruthy();
  expect(screen.getByText("€10.00")).toBeTruthy();
  expect(screen.getByText("(10.0%)")).toBeTruthy();
  expect(screen.getByText("past month")).toBeTruthy();
});

test("the info button opens the explain title", () => {
  line({
    explain: {
      label: "How the change is worked out",
      title: "Change, past month",
      rows: [
        { id: "value", label: "Value today", value: "€110.00" },
        { id: "paidIn", label: "Paid in", value: "−€100.00" },
      ],
      result: { label: "Change", value: "+€10.00" },
      note: "Return +10.0%: the change ÷ paid in.",
    },
  });
  fireEvent.click(
    screen.getByRole("button", { name: "How the change is worked out" }),
  );
  expect(
    screen.getByRole("dialog", { name: "Change, past month" }),
  ).toBeTruthy();
});

test("there is no info button without explain", () => {
  line();
  expect(screen.queryByRole("button")).toBeNull();
});
