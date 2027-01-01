import { ApiError } from "./api";
import { t } from "./messages";

/**
 * Throws, as the server would for a field, when the confirm field of form differs from the password field, so that a
 * mistyped new password is never sent.
 */
export function checkConfirmed(
  form: FormData,
  password: string,
  confirm: string,
) {
  if (form.get(password) !== form.get(confirm))
    throw new ApiError(422, {
      code: "validation_failed",
      message: t("field.confirmPassword.mismatch"),
      fields: { [confirm]: t("field.confirmPassword.mismatch") },
    });
}
