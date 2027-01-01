import { expect, test } from "vitest";
import { ApiError } from "./api";
import { type FieldMessage, formAlert, formErrors } from "./formErrors";
import { t } from "./messages";

/** A validation answer of the API, as a form's error names its fields. */
const invalid = (fields: Record<string, string>) =>
  new ApiError(422, { code: "validation_failed", message: "m", fields });

test("each shown field gets its message, and the alert the one it does not show", () => {
  const cases: [
    error: Error | null,
    shown: Record<string, FieldMessage>,
    field: string,
    wantField: string | undefined,
    wantAlert: string | undefined,
  ][] = [
    [null, {}, "name", undefined, undefined],
    [new Error("boom"), {}, "name", undefined, t("form.failed")],
    [
      invalid({ name: "bad" }),
      { name: "field.name.invalid" },
      "name",
      t("field.name.invalid"),
      undefined,
    ],
    [
      invalid({ name: "bad", token: "no" }),
      { name: "field.name.invalid" },
      "name",
      t("field.name.invalid"),
      t("form.failed"),
    ],
    [
      invalid({ repo: "No such repository" }),
      { repo: "server" },
      "repo",
      "No such repository",
      undefined,
    ],
    [
      invalid({ other: "bad" }),
      { name: "field.name.invalid" },
      "other",
      undefined,
      t("form.failed"),
    ],
  ];
  for (const [error, shown, field, wantField, wantAlert] of cases) {
    const errors = formErrors(error, shown);
    expect(errors.field(field)).toBe(wantField);
    expect(errors.alert).toBe(wantAlert);
  }
});

test("a conflict is the name field's taken message", () => {
  const errors = formErrors(
    new ApiError(409, { code: "conflict", message: "m", fields: {} }),
    { name: "field.name.invalid" },
    { conflict: { field: "name", message: "brokerage.name.taken" } },
  );
  expect(errors.field("name")).toBe(t("brokerage.name.taken"));
  expect(errors.alert).toBeUndefined();
});

test("a rate limit's alert says how long to wait", () => {
  const cases: [retryAfter: number | null, want: string][] = [
    [5, t("form.rateLimited", { seconds: "5" })],
    [1, t("form.rateLimited.one")],
    [null, t("form.rateLimited", { seconds: "60" })],
  ];
  for (const [retryAfter, want] of cases) {
    const error = new ApiError(
      429,
      { code: "rate_limited", message: "m", fields: {} },
      retryAfter,
    );
    expect(formErrors(error, {}).alert).toBe(want);
  }
});

test("explain answers the alert, and formError when it says nothing", () => {
  const error = new Error("boom");
  expect(formErrors(error, {}, { explain: () => "x" }).alert).toBe("x");
  expect(formErrors(error, {}, { explain: () => undefined }).alert).toBe(
    t("form.failed"),
  );
});

test("a field's message keeps its params", () => {
  const errors = formErrors(invalid({ stockShare: "bad" }), {
    stockShare: {
      key: "instrument.stockShare.invalid",
      params: { example: "0,6" },
    },
  });
  expect(errors.field("stockShare")).toBe(
    t("instrument.stockShare.invalid", { example: "0,6" }),
  );
});

test("formAlert is the error that no shown field names", () => {
  const cases: [error: Error, shown: string[], want: string | undefined][] = [
    [invalid({ password: "x" }), ["password"], undefined],
    [invalid({ x: "y" }), ["password"], t("form.failed")],
  ];
  for (const [error, shown, want] of cases)
    expect(formAlert(error, shown)).toBe(want);
});
