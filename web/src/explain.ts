import type { ChartPanelExplain } from "@grodt/piggybank";
import type { Chart } from "./api.gen";
import { type MessageKey, t } from "./messages";

/** An amount with a minus sign before it, unless it is a zero; a negative flips its sign. */
export const minus = (figure: string) =>
  /^[−-]/.test(figure)
    ? `+${figure.slice(1)}`
    : /[1-9]/.test(figure)
      ? `−${figure}`
      : figure;

/** An amount with a plus sign before it, unless it is a zero; a negative flips its sign. */
export const plus = (figure: string) =>
  /^[−-]/.test(figure)
    ? `−${figure.slice(1)}`
    : /[1-9]/.test(figure)
      ? `+${figure}`
      : figure;

/**
 * How a chart's change over a range is worked out, as its info button shows it, or nothing for a
 * price chart, which has no parts.
 */
export function explainChange(
  chart: Chart,
  range: string,
): ChartPanelExplain | undefined {
  const p = chart.parts;
  if (!p) return undefined;
  const all = range === "ALL";
  const rows: ChartPanelExplain["rows"] = [
    { id: "value", label: t("explain.valueToday"), value: p.endValue },
  ];
  if (p.start) {
    rows.push({
      id: "start",
      label: t("explain.valueOn", { date: p.start }),
      value: minus(p.startValue ?? ""),
    });
  }
  rows.push(
    { id: "paidIn", label: t("explain.paidIn"), value: minus(p.paidIn) },
    {
      id: "withdrawn",
      label: t("explain.withdrawn"),
      value: plus(p.withdrawn),
    },
  );
  return {
    label: t(all ? "explain.label.all" : "explain.label"),
    title: all
      ? t("explain.title.all")
      : t("explain.title", {
          words: t(`chart.words.${range}` as MessageKey),
        }),
    rows,
    result: {
      label: t(all ? "explain.profit" : "explain.change"),
      value: chart.change.text,
    },
    note: p.start
      ? t("explain.note", { ret: chart.return.text, date: p.start })
      : all
        ? t("explain.note.all", { ret: chart.return.text })
        : t("explain.note.noStart", { ret: chart.return.text }),
  };
}
