import { expect, test } from "vitest";
import { ranges } from "./ranges";

test("the ranges are the server's, in the order a chart switch shows them", () => {
  expect(ranges).toEqual(["1W", "1M", "3M", "6M", "YTD", "1Y", "ALL"]);
});
