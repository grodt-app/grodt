import { ConfirmSheet } from "@grodt/piggybank";
import { useMutation } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { ApiError } from "./api";
import { formAlert, formErrors } from "./formErrors";
import { t } from "./messages";

/**
 * A sheet that asks to confirm a deletion: line, then the fields children renders for the last error, then, with
 * password, the user's password, then a Delete button that calls onDelete with the form's data. A conflict answer
 * shows refusal, when given, which says in plain words why it cannot be deleted; an error that names one of fields
 * or the password is shown by its field; any other refusal shows what explain says of it, when it says anything.
 */
export function ConfirmDelete({
  title,
  line,
  open,
  onClose,
  onDelete,
  refusal,
  explain,
  password,
  confirmLabel,
  fields = [],
  children,
}: {
  title: string;
  line: string;
  open: boolean;
  onClose: () => void;
  onDelete: (form: FormData) => Promise<unknown>;
  refusal?: string;
  explain?: (error: ApiError) => string | null;
  password?: boolean;
  confirmLabel?: string;
  fields?: string[];
  children?: (error: Error | null) => ReactNode;
}) {
  const del = useMutation({ mutationFn: onDelete });
  const err = del.error;
  const errors = formErrors(err, { password: "delete.password.wrong" });
  const alert = formAlert(err, [...fields, "password"], {
    explain: (e) =>
      e instanceof ApiError
        ? refusal && e.code === "conflict"
          ? refusal
          : (explain?.(e) ?? undefined)
        : undefined,
  });
  return (
    <ConfirmSheet
      title={title}
      line={line}
      open={open}
      onClose={() => {
        del.reset();
        onClose();
      }}
      onConfirm={(data) => del.mutate(data)}
      pending={del.isPending}
      confirmLabel={confirmLabel ?? t("form.delete")}
      passwordLabel={password ? t("field.password") : undefined}
      error={errors.field("password")}
      alert={alert}
      failure={err}
    >
      {children?.(err)}
    </ConfirmSheet>
  );
}
