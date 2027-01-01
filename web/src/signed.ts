import type { SignedFigure } from "@grodt/piggybank";
import type { Signed } from "./api.gen";

/** A figure as PiggyBank draws it: the server's direction, or flat when it is not one it knows. */
export function signedFigure(figure: Signed): SignedFigure {
  const direction = figure.direction;
  return {
    text: figure.text,
    direction:
      direction === "up" || direction === "down" || direction === "flat"
        ? direction
        : "flat",
  };
}
