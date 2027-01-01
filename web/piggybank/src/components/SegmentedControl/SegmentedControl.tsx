import styles from "./SegmentedControl.module.css";

export type SegmentedControlProps = {
  legend: string;
  name: string;
  value: string;
  options: [string, string][];
  onChange: (value: string) => void;
  fill?: boolean;
};

/**
 * A row of quiet pills that choose one of options ([value, label] pairs), named legend for a screen reader. They are
 * radio buttons, so the keyboard moves between them and a screen reader says which is chosen; the chosen one is ink on
 * the track tint and bold, so that colour is not its only sign. The pills sit at the start of the row and scroll
 * sideways when they don't fit, choosing a partly hidden one scrolling it into view. Fill spreads the pills across the
 * row, as a chart's range switch does.
 */
export function SegmentedControl({
  legend,
  name,
  value,
  options,
  onChange,
  fill = false,
}: SegmentedControlProps) {
  return (
    <fieldset className={styles.root} data-fill={fill}>
      <legend className={styles.legend}>{legend}</legend>
      {options.map(([optionValue, label]) => (
        <label key={optionValue} className={styles.chip}>
          <input
            type="radio"
            name={name}
            value={optionValue}
            checked={optionValue === value}
            onChange={(event) => {
              const chip = event.currentTarget.closest("label");
              chip?.scrollIntoView?.({
                block: "nearest",
                inline: "nearest",
              });
              onChange(optionValue);
            }}
          />
          {label}
        </label>
      ))}
    </fieldset>
  );
}
