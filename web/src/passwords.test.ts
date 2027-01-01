import { expect, test } from "vitest";
import { t } from "./messages";
import { checkConfirmed } from "./passwords";

/** A form with these fields. */
function form(values: Record<string, string>): FormData {
  const data = new FormData();
  for (const [key, value] of Object.entries(values)) data.set(key, value);
  return data;
}

test("a confirmation that matches its password is not refused", () => {
  expect(() =>
    checkConfirmed(
      form({ password: "a", confirm: "a" }),
      "password",
      "confirm",
    ),
  ).not.toThrow();
});

test("a mistyped confirmation is refused on its own field", () => {
  let error: unknown;
  try {
    checkConfirmed(
      form({ password: "a", confirm: "b" }),
      "password",
      "confirm",
    );
  } catch (caught) {
    error = caught;
  }
  expect(error).toMatchObject({
    status: 422,
    code: "validation_failed",
    fields: { confirm: t("field.confirmPassword.mismatch") },
  });
});
