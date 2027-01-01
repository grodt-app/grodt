import styles from "./HiddenField.module.css";

export type HiddenFieldProps = {
  name: string;
  value: string;
};

/** A value the form sends without showing it, such as the id a picker chose. */
export function HiddenField({ name, value }: HiddenFieldProps) {
  return (
    <input
      className={styles.root}
      type="hidden"
      name={name}
      value={value}
      readOnly
    />
  );
}
