import { expect, test } from "vitest";
import type { Signed } from "./api.gen";
import { signedFigure } from "./signed";

const signed = (direction: string, text = "+€20.00"): Signed => ({
  text,
  direction,
});

test("each of the server's directions stays as it is", () => {
  for (const direction of ["up", "down", "flat"] as const) {
    expect(signedFigure(signed(direction))).toEqual({
      text: "+€20.00",
      direction,
    });
  }
});

test("a direction PiggyBank does not know is flat", () => {
  expect(signedFigure(signed("sideways", "0.00%"))).toEqual({
    text: "0.00%",
    direction: "flat",
  });
});
