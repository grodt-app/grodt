import styles from "./FormAlert.module.css";

export type FormAlertProps = {
  message?: string;
};

/** A form's alert: the message of its error that no field shows. */
export function FormAlert({ message }: FormAlertProps) {
  if (!message) return null;
  return (
    <p role="alert" className={styles.root}>
      {message}
    </p>
  );
}
