import type { ErrorDetail, ErrorResponse } from "./api.gen";

/** An error answer of the API, in its one error shape. */
export class ApiError extends Error {
  status: number;
  code: string;
  fields: ErrorDetail["fields"];
  /** Where cash would fall short, sent with insufficient_cash; null otherwise. */
  shortfall: ErrorDetail["shortfall"];
  /** The seconds of the Retry-After header, as sent with rate_limited; null without one. */
  retryAfter: number | null;
  constructor(
    status: number,
    detail: Pick<ErrorDetail, "code" | "message" | "fields"> &
      Partial<Pick<ErrorDetail, "shortfall">>,
    retryAfter: number | null = null,
  ) {
    super(detail.message);
    this.status = status;
    this.code = detail.code;
    this.fields = detail.fields;
    this.shortfall = detail.shortfall ?? null;
    this.retryAfter = retryAfter;
  }
}

/**
 * Calls the API at path (for example "/api/v1/meta") and returns its JSON answer, or undefined for 204.
 * A write always sends Content-Type: application/json, which the server requires even without a body, and headers.
 * An error answer throws an ApiError.
 */
export async function api<T>(
  method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE",
  path: string,
  body?: unknown,
  headers?: Record<string, string>,
): Promise<T> {
  const res = await fetch(
    path,
    method === "GET"
      ? undefined
      : {
          method,
          headers: { "Content-Type": "application/json", ...headers },
          body: body === undefined ? undefined : JSON.stringify(body),
        },
  );
  if (res.ok) return res.status === 204 ? (undefined as T) : res.json();
  return throwApiError(res, method, path);
}

/**
 * Sends body as JSON to path with POST, as api does, and returns the answer as a Blob, for a file the server makes.
 * An error answer throws an ApiError, as api's does.
 */
export async function apiBlob(path: string, body: unknown): Promise<Blob> {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.ok) return res.blob();
  return throwApiError(res, "POST", path);
}

/** Throws the error answer of res, as an ApiError, naming the call that got it. */
async function throwApiError(
  res: Response,
  method: string,
  path: string,
): Promise<never> {
  // A proxy in front of the server may answer with something other than the error shape.
  const answer: Partial<ErrorResponse> = await res.json().catch(() => ({}));
  const retryAfter = Number.parseInt(res.headers.get("Retry-After") ?? "", 10);
  throw new ApiError(
    res.status,
    answer.error ?? {
      code: "unknown",
      message: `${method} ${path} answered ${res.status}`,
      fields: null,
    },
    Number.isNaN(retryAfter) ? null : retryAfter,
  );
}

/** Whether error is the API's answer that the address names nothing. */
export const isNotFound = (error: Error | null) =>
  error instanceof ApiError && error.status === 404;

/**
 * Whether err means the session ended: a 401 means that only for someone who was logged in, because the login form's
 * own wrong password is a 401 too.
 */
export const endsSession = (err: unknown, loggedIn: boolean) =>
  err instanceof ApiError && err.status === 401 && loggedIn;

/**
 * A random key of 32 hexadecimal digits, such as a form's Idempotency-Key or a plugin flow's key. crypto.randomUUID
 * needs HTTPS, which a server on a home network may not have.
 */
export const newKey = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
