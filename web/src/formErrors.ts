import { ApiError } from "./api";
import { type MessageKey, t } from "./messages";

/** How a form shows one field's error: a message, a message with params, or the server's own text. */
export type FieldMessage =
  | MessageKey
  | { key: MessageKey; params: Record<string, string> }
  | "server";

/** The message for a form's error that no field shows: too many attempts, or that it did not work. */
export function formError(error: Error): string {
  if (!(error instanceof ApiError && error.code === "rate_limited"))
    return t("form.failed");
  // The server's window is a minute, so a missing Retry-After means at most 60 seconds.
  const seconds = error.retryAfter ?? 60;
  return seconds === 1
    ? t("form.rateLimited.one")
    : t("form.rateLimited", { seconds: String(seconds) });
}

/** The message of a form error that no field shows, or undefined when every field it names is shown. */
export function formAlert(
  error: Error | null,
  shown: string[],
  options: {
    conflict?: string;
    explain?: (error: Error) => string | undefined;
  } = {},
): string | undefined {
  if (!error) return undefined;
  if (
    error instanceof ApiError &&
    ((options.conflict &&
      error.code === "conflict" &&
      shown.includes(options.conflict)) ||
      (error.fields &&
        Object.keys(error.fields).length > 0 &&
        Object.keys(error.fields).every((name) => shown.includes(name))))
  )
    return undefined;
  return options.explain?.(error) ?? formError(error);
}

/** The message each field a form shows gets from error, and the alert for the one it does not. */
export function formErrors(
  error: Error | null,
  shown: Record<string, FieldMessage>,
  options: {
    conflict?: { field: string; message: MessageKey };
    explain?: (error: Error) => string | undefined;
  } = {},
): { field: (name: string) => string | undefined; alert: string | undefined } {
  const field = (name: string): string | undefined => {
    if (!error) return undefined;
    if (
      error instanceof ApiError &&
      error.code === "conflict" &&
      options.conflict?.field === name
    )
      return t(options.conflict.message);
    if (error instanceof ApiError && name in shown) {
      const server = error.fields?.[name];
      if (!server) return undefined;
      const message = shown[name];
      if (message === "server") return server;
      if (typeof message === "string") return t(message);
      return t(message.key, message.params);
    }
    return undefined;
  };
  return {
    field,
    alert: formAlert(error, Object.keys(shown), {
      conflict: options.conflict?.field,
      explain: options.explain,
    }),
  };
}
