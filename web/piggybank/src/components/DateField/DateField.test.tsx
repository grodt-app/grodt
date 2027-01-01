// @vitest-environment happy-dom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { fullDayLabel, monthTitle } from "#internal/calendar";
import { DateField, type DateFieldProps } from "./DateField";

afterEach(cleanup);

const props: DateFieldProps = {
  name: "date",
  label: "Date",
  defaultValue: "2026-11-24",
  today: "2026-11-24",
  max: "2026-11-30",
  locale: "en-GB",
  previousMonthLabel: "Previous month",
  nextMonthLabel: "Next month",
  todayLabel: "Today",
  yesterdayLabel: "Yesterday",
};

/** The field with overrides, and the pill, named label and the day's word. */
const field = (over: Partial<DateFieldProps> = {}, pillName = "Date Today") => {
  const { container } = render(<DateField {...props} {...over} />);
  const pill = screen.getByRole("button", { name: pillName });
  return { container, pill };
};

const day = (value: string) =>
  screen.getByRole("button", { name: fullDayLabel(value, props.locale) });

test("its input is required when given required", () => {
  const { container } = field({ required: true });
  const input = container.querySelector(
    'input[name="date"]',
  ) as HTMLInputElement;
  expect(input.required).toBe(true);
});

test("the pill shows today in the caller's word", () => {
  field({ defaultValue: "2026-11-24" });
  expect(screen.getByRole("button", { name: "Date Today" })).toBeTruthy();
});

test("the pill shows yesterday in the caller's word", () => {
  field({ defaultValue: "2026-11-23" }, "Date Yesterday");
  expect(screen.getByRole("button", { name: "Date Yesterday" })).toBeTruthy();
});

test("an empty field shows its empty label", () => {
  const { container, pill } = field(
    { defaultValue: "", emptyLabel: "Choose a date" },
    "Date Choose a date",
  );
  expect(pill.textContent).toBe("Choose a date");
  const input = container.querySelector(
    'input[name="date"]',
  ) as HTMLInputElement;
  expect(input.value).toBe("");
});

test("a required empty field makes its form invalid until a day is picked", () => {
  render(
    <form>
      <DateField
        {...props}
        defaultValue=""
        emptyLabel="Choose a date"
        required
      />
    </form>,
  );
  const form = document.querySelector("form") as HTMLFormElement;
  expect(form.checkValidity()).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: "Date Choose a date" }));
  fireEvent.click(
    screen.getByRole("button", { name: fullDayLabel("2026-11-20", "en-GB") }),
  );
  expect(form.checkValidity()).toBe(true);
});

test("an empty field that is not required leaves its form valid", () => {
  render(
    <form>
      <DateField {...props} defaultValue="" emptyLabel="Choose a date" />
    </form>,
  );
  const form = document.querySelector("form") as HTMLFormElement;
  expect(form.checkValidity()).toBe(true);
});

test("a field's value input is out of the tab order and hidden from a screen reader", () => {
  const { container } = field();
  const input = container.querySelector(
    'input[name="date"]',
  ) as HTMLInputElement;
  expect(input.tabIndex).toBe(-1);
  expect(input.getAttribute("aria-hidden")).toBe("true");
});

test("an empty field opens on today's month with nothing chosen", () => {
  const { pill } = field(
    {
      defaultValue: "",
      emptyLabel: "Choose a date",
      today: "2026-12-22",
      max: undefined,
    },
    "Date Choose a date",
  );
  fireEvent.click(pill);
  expect(screen.getByText("December 2026")).toBeTruthy();
  expect(
    screen.getByRole("button", { name: fullDayLabel("2026-12-22", "en-GB") })
      .tabIndex,
  ).toBe(0);
  expect(document.querySelectorAll('button[aria-pressed="true"]')).toHaveLength(
    0,
  );
});

test("an empty field with max before today opens on max's month", () => {
  const { pill } = field(
    {
      defaultValue: "",
      emptyLabel: "Choose a date",
      today: "2026-12-22",
      max: "2026-10-05",
    },
    "Date Choose a date",
  );
  fireEvent.click(pill);
  expect(screen.getByText(monthTitle(2026, 10, "en-GB"))).toBeTruthy();
});

test("picking a day in an empty field calls onChange with it", () => {
  const days: string[] = [];
  const { pill } = field(
    {
      defaultValue: "",
      emptyLabel: "Choose a date",
      today: "2026-12-22",
      max: undefined,
      onChange: (day) => days.push(day),
    },
    "Date Choose a date",
  );
  fireEvent.click(pill);
  fireEvent.click(day("2026-12-03"));
  expect(days).toEqual(["2026-12-03"]);
});

test("opening the pill shows the month grid", () => {
  const { pill } = field();
  fireEvent.click(pill);
  expect(
    screen.getByRole("group", { name: monthTitle(2026, 11, "en-GB") }),
  ).toBeTruthy();
});

test("a day later than the last allowed is disabled", () => {
  const { pill } = field({ max: "2026-11-26" });
  fireEvent.click(pill);
  expect((day("2026-11-26") as HTMLButtonElement).disabled).toBe(false);
  expect((day("2026-11-27") as HTMLButtonElement).disabled).toBe(true);
});

test("choosing a day sets the value input's value", () => {
  const { pill, container } = field();
  fireEvent.click(pill);
  fireEvent.click(day("2026-11-20"));
  const input = container.querySelector(
    'input[name="date"]',
  ) as HTMLInputElement;
  expect(input.name).toBe("date");
  expect(input.value).toBe("2026-11-20");
  const shown = screen.getByRole("button", { name: /^Date / });
  expect(shown.textContent).toContain("20");
});

test("an arrow key moves by a day", async () => {
  const { pill } = field();
  fireEvent.click(pill);
  const today = day("2026-11-24");
  today.focus();
  fireEvent.keyDown(today, { key: "ArrowLeft" });
  await waitFor(() => expect(document.activeElement).toBe(day("2026-11-23")));
});

test("an error describes the pill", () => {
  const { pill } = field({ error: "Pick a day" });
  const message = screen.getByText("Pick a day");
  expect(pill.getAttribute("aria-describedby")).toBe(message.id);
});

test("without a max no day is refused", () => {
  const { pill } = field({ max: undefined });
  fireEvent.click(pill);
  expect((day("2026-11-30") as HTMLButtonElement).disabled).toBe(false);
  expect(
    (screen.getByRole("button", { name: "Next month" }) as HTMLButtonElement)
      .disabled,
  ).toBe(false);
});

test("choosing another day calls onChange with it", () => {
  const days: string[] = [];
  const { pill } = field({ onChange: (day) => days.push(day) });
  fireEvent.click(pill);
  fireEvent.click(day("2026-11-20"));
  expect(days).toEqual(["2026-11-20"]);
});

test("with value it is controlled and shows the value the caller gives it", () => {
  const changes: string[] = [];
  const { rerender, container } = render(
    <DateField
      {...props}
      value="2026-11-24"
      onChange={(value) => changes.push(value)}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Date Today" }));
  fireEvent.click(day("2026-11-20"));
  expect(changes).toEqual(["2026-11-20"]);
  const input = container.querySelector(
    'input[name="date"]',
  ) as HTMLInputElement;
  expect(input.value).toBe("2026-11-24");
  rerender(
    <DateField
      {...props}
      value="2026-11-20"
      onChange={(value) => changes.push(value)}
    />,
  );
  expect(input.value).toBe("2026-11-20");
  expect(screen.getByRole("button", { name: /^Date / }).textContent).toContain(
    "20",
  );
});
