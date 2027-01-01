// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { type ChartData, type ChartPoint } from "../Chart/Chart";
import { ChartPanel, type ChartPanelProps } from "./ChartPanel";

afterEach(cleanup);

const points: ChartPoint[] = [
  {
    date: "2026-01-01",
    value: { amount: "100", text: "€100.00" },
  },
  {
    date: "2026-02-01",
    value: { amount: "110", text: "€110.00" },
  },
];

const chart: ChartData = {
  change: { text: "+€10.00", direction: "up" },
  return: { text: "+10.0%", direction: "up" },
  points,
};

function panel(props: Partial<ChartPanelProps> = {}) {
  return render(
    <ChartPanel
      chart={chart}
      range="1M"
      onRange={() => {}}
      stale={false}
      label="Net worth"
      changeLabel="Change"
      returnLabel="Return"
      words="past month"
      rangeLegend="Range"
      ranges={["1W", "1M", "1Y", "ALL"]}
      {...props}
    />,
  );
}

test("its line shows the change, the return in brackets and the range in words", () => {
  panel();
  expect(screen.getByText("Change")).toBeTruthy();
  expect(screen.getByText("€10.00")).toBeTruthy();
  expect(screen.getByText("(10.0%)")).toBeTruthy();
  expect(screen.getByText("past month")).toBeTruthy();
});

test("the return in brackets has no sign", () => {
  panel();
  expect(screen.queryByText("(+10.0%)")).toBeNull();
});

test("a down return still has its sign in its text, hidden", () => {
  const { container } = panel({
    chart: { ...chart, return: { text: "-8.40%", direction: "down" } },
  });
  expect(container.textContent).toContain("-");
});

test("it offers no Profit switch", () => {
  panel();
  expect(screen.queryByRole("radio", { name: "Profit" })).toBeNull();
});

test("with directionLabels the change line says which way it went", () => {
  panel({
    directionLabels: { up: "Up", down: "Down", flat: "Unchanged" },
  });
  expect(screen.getByText("Up")).toBeTruthy();
});

test("the info button is there only with explain, and shows its rows", () => {
  const { unmount } = panel();
  expect(
    screen.queryByRole("button", { name: "How the change is worked out" }),
  ).toBeNull();
  unmount();
  panel({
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
  const dialog = screen.getByRole("dialog", { name: "Change, past month" });
  expect(screen.getByText("Value today")).toBeTruthy();
  expect(screen.getByText("−€100.00")).toBeTruthy();
  expect(dialog).toBeTruthy();
});

test("the range radios mark the chosen one and report a pick", () => {
  const onRange = vi.fn();
  panel({ onRange });
  expect(
    (screen.getByRole("radio", { name: "1M" }) as HTMLInputElement).checked,
  ).toBe(true);
  fireEvent.click(screen.getByRole("radio", { name: "1Y" }));
  expect(onRange).toHaveBeenCalledWith("1Y");
});

test("rangeLabels names a range", () => {
  panel({ rangeLabels: { ALL: "All" } });
  expect(screen.getByRole("radio", { name: "All" })).toBeTruthy();
});

test("while stale it is busy", () => {
  const { container } = panel({ stale: true });
  expect(
    container.querySelector("[aria-busy]")?.getAttribute("aria-busy"),
  ).toBe("true");
});

test("the chart is tall and its range switch spreads across the row", () => {
  const { container } = panel();
  expect(container.querySelector('[data-tall="true"]')).toBeTruthy();
  const fieldset = container.querySelector("fieldset");
  expect(fieldset?.hasAttribute("data-variant")).toBe(false);
  expect(fieldset?.getAttribute("data-fill")).toBe("true");
});
