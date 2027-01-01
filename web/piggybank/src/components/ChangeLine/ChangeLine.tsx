import { splitSign } from "../../internal/sign";
import {
  type DirectionLabels,
  Figure,
  type SignedFigure,
} from "../Figure/Figure";
import { InfoPopover } from "../InfoPopover/InfoPopover";
import { SumList, type SumListProps } from "../SumList/SumList";
import { VisuallyHidden } from "../VisuallyHidden/VisuallyHidden";
import styles from "./ChangeLine.module.css";

export type ChartPanelExplain = {
  label: string;
  title: string;
  rows: SumListProps["rows"];
  result: { label: string; value: string };
  note: string;
};

export type ChangeLineProps = {
  change: SignedFigure;
  return: SignedFigure;
  words: string;
  changeLabel: string;
  returnLabel: string;
  directionLabels?: DirectionLabels;
  explain?: ChartPanelExplain;
};

/**
 * A hero's change line: the change, the return in brackets and the range in words, with an info
 * button that works the change out when given the explanation.
 */
export function ChangeLine({
  change,
  return: returnFigure,
  words,
  changeLabel,
  returnLabel,
  directionLabels,
  explain,
}: ChangeLineProps) {
  const [returnSign, returnText] = splitSign(returnFigure.text);
  return (
    <div className={styles.root}>
      <VisuallyHidden>{changeLabel}</VisuallyHidden>
      <Figure figure={change} directionLabels={directionLabels} />
      <span
        className={styles.return}
        data-flat={returnFigure.direction === "flat" ? "true" : undefined}
      >
        <VisuallyHidden>{returnLabel} </VisuallyHidden>(
        {returnSign && <VisuallyHidden>{returnSign}</VisuallyHidden>}
        {returnText})
      </span>
      <span className={styles.words}>{words}</span>
      {explain && (
        <InfoPopover label={explain.label} title={explain.title}>
          <SumList
            rows={explain.rows}
            result={explain.result}
            note={explain.note}
          />
        </InfoPopover>
      )}
    </div>
  );
}
