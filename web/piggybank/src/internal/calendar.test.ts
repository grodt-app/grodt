// @vitest-environment node
import { expect, test } from "vitest";
import {
  addDays,
  addMonths,
  cappedTo,
  dayLabel,
  daysInMonth,
  firstDayOfWeek,
  leadingBlanks,
  monthTitle,
  movedDay,
  weekdayNames,
} from "./calendar";

test("a day moves by days, across months and years", () => {
  expect(addDays("2026-03-01", -1)).toBe("2026-02-28");
  expect(addDays("2024-02-28", 1)).toBe("2024-02-29");
  expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
  expect(addDays("2026-11-30", -7)).toBe("2026-11-23");
});

test("a day moves by months, its number clamped to a shorter month", () => {
  expect(addMonths("2026-03-31", -1)).toBe("2026-02-28");
  expect(addMonths("2026-01-31", 1)).toBe("2026-02-28");
  expect(addMonths("2024-01-31", 1)).toBe("2024-02-29");
  expect(addMonths("2026-12-15", 1)).toBe("2027-01-15");
  expect(addMonths("2026-01-15", -1)).toBe("2025-12-15");
});

test("a month starts where its first day falls", () => {
  const table: [year: number, month: number, days: number][] = [
    [2024, 2, 29],
    [2026, 2, 28],
    [2026, 11, 30],
    [2026, 12, 31],
  ];
  for (const [year, month, days] of table) {
    expect(daysInMonth(year, month)).toBe(days);
  }
});

test("the blanks before the 1st follow the week's first day", () => {
  // 1 November 2026 is a Sunday.
  expect(leadingBlanks(2026, 11, 1)).toBe(6);
  expect(leadingBlanks(2026, 11, 7)).toBe(0);
  expect(leadingBlanks(2026, 12, 1)).toBe(1);
});

test("the week starts where the locale says, on Monday when it cannot say", () => {
  expect(firstDayOfWeek("en-GB")).toBe(1);
  expect(firstDayOfWeek("en-US")).toBe(7);
  expect(firstDayOfWeek("not a locale!")).toBe(1);
});

test("the weekday names start at the week's first day", () => {
  expect(weekdayNames("en-GB", 1)).toEqual(["M", "T", "W", "T", "F", "S", "S"]);
  expect(weekdayNames("en-GB", 7)[0]).toBe("S");
});

test("a day is named in the caller's words, or by its date", () => {
  expect(
    dayLabel("2026-11-30", "2026-11-30", "en-GB", "Today", "Yesterday"),
  ).toBe("Today");
  expect(
    dayLabel("2026-11-29", "2026-11-30", "en-GB", "Today", "Yesterday"),
  ).toBe("Yesterday");
  const label = dayLabel(
    "2026-11-24",
    "2026-11-30",
    "en-GB",
    "Today",
    "Yesterday",
  );
  expect(label).toContain("24");
  expect(label).toContain("2026");
});

test("a month is titled in the locale", () => {
  expect(monthTitle(2026, 11, "en-GB")).toBe("November 2026");
});

test("a key moves a day, a week or a month, and another key does nothing", () => {
  const table: [key: string, day: string][] = [
    ["ArrowLeft", "2026-11-23"],
    ["ArrowRight", "2026-11-25"],
    ["ArrowUp", "2026-11-17"],
    ["ArrowDown", "2026-12-01"],
    ["PageUp", "2026-10-24"],
    ["PageDown", "2026-12-24"],
  ];
  for (const [key, day] of table) {
    expect(movedDay("2026-11-24", key)).toBe(day);
  }
  expect(movedDay("2026-11-24", "Escape")).toBeNull();
});

test("a day is capped at the last one allowed", () => {
  expect(cappedTo("2026-11-24", "2026-11-30")).toBe("2026-11-24");
  expect(cappedTo("2026-12-01", "2026-11-30")).toBe("2026-11-30");
  expect(cappedTo("2026-11-30", "2026-11-30")).toBe("2026-11-30");
});
