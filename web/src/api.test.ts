import { afterEach, expect, test, vi } from "vitest";
import { ApiError, api, endsSession } from "./api";

function answer(status: number, body: string | null) {
  const fetch = vi.fn(async () => new Response(body, { status }));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

afterEach(() => vi.unstubAllGlobals());

test("a read sends no options and returns the JSON answer", async () => {
  const fetch = answer(200, '{"serverVersion":"1.2.3"}');
  expect(await api("GET", "/api/v1/meta")).toEqual({ serverVersion: "1.2.3" });
  expect(fetch).toHaveBeenCalledWith("/api/v1/meta", undefined);
});

test("every write sends a JSON content type, even without a body", async () => {
  const fetch = answer(204, null);
  expect(await api("DELETE", "/api/v1/things/1")).toBeUndefined();
  expect(fetch).toHaveBeenCalledWith("/api/v1/things/1", {
    method: "DELETE",
    headers: { "Content-Type": "application/json" },
    body: undefined,
  });
});

test("a write sends its body as JSON", async () => {
  const fetch = answer(200, "{}");
  await api("POST", "/api/v1/things", { name: "x" });
  expect(fetch).toHaveBeenCalledWith("/api/v1/things", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: '{"name":"x"}',
  });
});

test("a write sends the headers it is given", async () => {
  const fetch = answer(201, "{}");
  await api("POST", "/api/v1/things", {}, { "Idempotency-Key": "k" });
  expect(fetch).toHaveBeenCalledWith("/api/v1/things", {
    method: "POST",
    headers: { "Content-Type": "application/json", "Idempotency-Key": "k" },
    body: "{}",
  });
});

test("the error shape becomes an ApiError with its code, message and fields", async () => {
  answer(
    400,
    '{"error":{"code":"bad_request","message":"Name is missing.","fields":{"name":"required"},"pluginId":null}}',
  );
  const err = await api("POST", "/api/v1/things", {}).catch((e) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect(err).toMatchObject({
    status: 400,
    code: "bad_request",
    message: "Name is missing.",
    fields: { name: "required" },
  });
});

test("an answer that is not the error shape still becomes an ApiError", async () => {
  answer(502, "<html>Bad gateway</html>");
  const err = await api("GET", "/api/v1/meta").catch((e) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect(err).toMatchObject({ status: 502, code: "unknown", fields: null });
});

test("a rate_limited answer carries the seconds of its Retry-After", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          '{"error":{"code":"rate_limited","message":"Too many attempts.","fields":null,"pluginId":null}}',
          { status: 429, headers: { "Retry-After": "42" } },
        ),
    ),
  );
  const err = await api("POST", "/api/v1/session", {}).catch((e) => e);
  expect(err).toMatchObject({
    status: 429,
    code: "rate_limited",
    retryAfter: 42,
  });
  answer(500, "{}");
  expect(await api("GET", "/api/v1/meta").catch((e) => e)).toMatchObject({
    retryAfter: null,
  });
});

test("a 401 ends the session only for someone logged in", () => {
  const unauthorized = new ApiError(401, {
    code: "unauthorized",
    message: "The username or the password is wrong.",
    fields: null,
  });
  const forbidden = new ApiError(403, {
    code: "forbidden",
    message: "You may not do that.",
    fields: null,
  });
  const invalid = new ApiError(422, {
    code: "invalid",
    message: "Name is missing.",
    fields: null,
  });
  const cases: [unknown, boolean, boolean][] = [
    [unauthorized, true, true],
    [unauthorized, false, false],
    [forbidden, true, false],
    [invalid, true, false],
    [new Error("x"), true, false],
  ];
  for (const [err, loggedIn, ends] of cases)
    expect(endsSession(err, loggedIn)).toBe(ends);
});
