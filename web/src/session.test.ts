import { QueryClient } from "@tanstack/react-query";
import { expect, test } from "vitest";
import type { Me } from "./api.gen";
import { startSession } from "./session";

test("a login drops every cached answer but who is logged in and whether setup is needed", () => {
  const qc = new QueryClient();
  qc.setQueryData(["screens", "home"], { balance: "1" });
  qc.setQueryData(["accounts"], []);
  qc.setQueryData(["me"], null);
  qc.setQueryData(["setup"], { needed: false });
  const me = { username: "ana" } as Me;
  startSession(qc, me);
  expect(qc.getQueryData(["screens", "home"])).toBeUndefined();
  expect(qc.getQueryData(["accounts"])).toBeUndefined();
  expect(qc.getQueryData(["setup"])).toEqual({ needed: false });
  expect(qc.getQueryData(["me"])).toBe(me);
});
