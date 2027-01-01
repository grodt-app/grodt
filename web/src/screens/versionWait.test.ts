import { expect, test } from "vitest";
import type { ServerUpdate } from "../api.gen";
import { afterPoll } from "./versionWait";

const update = (over: Partial<ServerUpdate> = {}): ServerUpdate => ({
  mode: "updater",
  running: "v0.18.0",
  latest: null,
  checked: null,
  checkError: null,
  updating: false,
  last: null,
  command: "",
  ...over,
});

test("a failed request keeps waiting, and times out after three minutes", () => {
  expect(afterPoll("v0.18.0", undefined, 0)).toBe("wait");
  expect(afterPoll("v0.18.0", undefined, 180000)).toBe("timeout");
});

test("an update still running keeps waiting, and times out after three minutes", () => {
  expect(afterPoll("v0.18.0", update({ updating: true }), 0)).toBe("wait");
  expect(afterPoll("v0.18.0", update({ updating: true }), 180000)).toBe(
    "timeout",
  );
});

test("a newer running version reloads onto the new web app", () => {
  expect(afterPoll("v0.18.0", update({ running: "v0.18.1" }), 1000)).toBe(
    "reload",
  );
});

test("the same running version stops waiting and shows the answer", () => {
  expect(afterPoll("v0.18.0", update(), 1000)).toBe("show");
});
