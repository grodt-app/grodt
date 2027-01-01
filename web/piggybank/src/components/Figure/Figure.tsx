import { splitSign } from "../../internal/sign";
import { VisuallyHidden } from "../VisuallyHidden/VisuallyHidden";
import styles from "./Figure.module.css";

export type SignedFigure = {
  text: string;
  direction: "up" | "down" | "flat";
};

export type DirectionLabels = {
  up: string;
  down: string;
  flat: string;
};

export type FigureProps = {
  figure: SignedFigure;
  size?: "default" | "small";
  directionLabels?: DirectionLabels;
};

/**
 * A change or a return in ink, whichever way it moved: an arrow in place of its sign (The Arrow,
 * Not Colour Rule); flat is muted, with no arrow. With directionLabels, a screen reader also
 * hears the direction.
 */
export function Figure({
  figure,
  size = "default",
  directionLabels,
}: FigureProps) {
  const [sign, text]: [string, string] =
    figure.direction === "flat" ? ["", figure.text] : splitSign(figure.text);
  return (
    <span
      className={styles.root}
      data-direction={figure.direction}
      data-size={size}
    >
      {figure.direction !== "flat" && (
        <span className={styles.arrow} data-part="arrow" aria-hidden="true">
          {figure.direction === "up" ? "▲" : "▼"}
        </span>
      )}
      {sign && <VisuallyHidden>{sign}</VisuallyHidden>}
      {text}
      {directionLabels && (
        <>
          {" "}
          <VisuallyHidden>{directionLabels[figure.direction]}</VisuallyHidden>
        </>
      )}
    </span>
  );
}
