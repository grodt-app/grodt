// @vitest-environment node
import { expect, test } from "vitest";
import { splitSign } from "./sign";

const table: [text: string, sign: string, rest: string][] = [
  ["+18,76%", "+", "18,76%"],
  ["-8,40%", "-", "8,40%"],
  ["−8,40%", "−", "8,40%"],
  ["0,00%", "", "0,00%"],
  ["€+1.00", "", "€+1.00"],
  ["", "", ""],
];

test.each(table)("splitSign(%j) is %j and %j", (text, sign, rest) => {
  expect(splitSign(text)).toEqual([sign, rest]);
});
