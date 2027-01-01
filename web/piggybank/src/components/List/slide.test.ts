import { expect, test } from "vitest";
import { milliseconds, moves } from "./slide";

const tops = (...rows: [string, number][]) => new Map(rows);

test.each([
  ["nothing moved", tops(["a", 0], ["b", 72]), tops(["a", 0], ["b", 72]), []],
  [
    "two rows swapped",
    tops(["a", 0], ["b", 72]),
    tops(["b", 0], ["a", 72]),
    [
      { id: "b", dy: 72 },
      { id: "a", dy: -72 },
    ],
  ],
  [
    "a new row is not a move",
    tops(["a", 0]),
    tops(["n", 0], ["a", 72]),
    [{ id: "a", dy: -72 }],
  ],
  ["the first layout has nothing before it", tops(), tops(["a", 0]), []],
])("moves: %s", (_, before, after, want) => {
  expect(moves(before, after)).toEqual(want);
});

test.each([
  ["240ms", 240],
  [" 280ms ", 280],
  ["1.2s", 1200],
  ["0ms", 0],
  ["", 0],
])("milliseconds(%j) is %d", (value, want) => {
  expect(milliseconds(value)).toBe(want);
});
