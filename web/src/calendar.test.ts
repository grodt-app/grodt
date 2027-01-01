import { expect, test } from "vitest";
import { timeZones, weekdayNames } from "./calendar";

test("the weekday names start at the week's first day", () => {
  expect(weekdayNames("en-GB", 1)).toEqual(["M", "T", "W", "T", "F", "S", "S"]);
  expect(weekdayNames("en-GB", 7)[0]).toBe("S");
});

test("the weekday names are narrow or long", () => {
  expect(weekdayNames("en-GB", 1, "long")).toEqual([
    "Monday",
    "Tuesday",
    "Wednesday",
    "Thursday",
    "Friday",
    "Saturday",
    "Sunday",
  ]);
});

test("the time zones are the browser's, with the current one in it", () => {
  const zones = timeZones("Europe/Budapest");
  expect(zones.filter((z) => z === "Europe/Budapest")).toHaveLength(1);
  if (!Intl.supportedValuesOf("timeZone").includes("Europe/Budapest")) {
    expect(zones[0]).toBe("Europe/Budapest");
  } else {
    expect(zones[0]).toBe(Intl.supportedValuesOf("timeZone")[0]);
  }
  expect(timeZones("Mars/Olympus")[0]).toBe("Mars/Olympus");
});
