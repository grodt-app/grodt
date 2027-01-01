import { type ReactNode, useMemo } from "react";
import { Form } from "../Form/Form";
import { FormAlert } from "../FormAlert/FormAlert";
import { Sheet } from "../Sheet/Sheet";
import { Submit } from "../Submit/Submit";
import { Text } from "../Text/Text";
import { TextField } from "../TextField/TextField";
import styles from "./ConfirmSheet.module.css";

export type ConfirmSheetProps = {
  title: string;
  line: string;
  open: boolean;
  onClose: () => void;
  onConfirm: (data: FormData) => void;
  pending: boolean;
  confirmLabel: string;
  passwordLabel?: string;
  error?: string;
  alert?: string;
  /** The failed confirmation, whose arrival moves the focus to the invalid field. */
  failure?: Error | null;
  children?: ReactNode;
};

/**
 * A sheet that asks to confirm a deletion: the line, then any extra fields, the user's password
 * when it has one, an alert, and a destructive button that hands the form's data to onConfirm.
 */
export function ConfirmSheet({
  title,
  line,
  open,
  onClose,
  onConfirm,
  pending,
  confirmLabel,
  passwordLabel,
  error,
  alert,
  failure,
  children,
}: ConfirmSheetProps) {
  // A refusal, as an error the form focuses the invalid field for; its text is what the field or the alert shows.
  const formError = useMemo(() => {
    const text = error || alert;
    return text ? new Error(text) : null;
  }, [error, alert]);
  return (
    <Sheet title={title} open={open} onClose={onClose}>
      <Form onSubmit={(data) => onConfirm(data)} error={failure ?? formError}>
        <div className={styles.line}>
          <Text>{line}</Text>
        </div>
        {children}
        {passwordLabel && (
          <TextField
            name="password"
            type="password"
            label={passwordLabel}
            autoComplete="current-password"
            required
            error={error}
          />
        )}
        <FormAlert message={alert} />
        <Submit danger always pending={pending}>
          {confirmLabel}
        </Submit>
      </Form>
    </Sheet>
  );
}
