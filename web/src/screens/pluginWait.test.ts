import { expect, test } from "vitest";
import type { Plugin } from "../api.gen";
import { type Awaiting, pollInterval, settled } from "./pluginWait";

/** A plugin as the list sends it, with only the fields these rules read. */
const plugin = (id: string, status: string, version: string | null = null) =>
  ({ id, status, version }) as Plugin;

test("settled is when the list shows an install, no longer shows a removal, or shows an update", () => {
  const cases: [string, Awaiting, Plugin[], boolean][] = [
    [
      "installed, listed",
      { kind: "installed", id: "a" },
      [plugin("a", "running")],
      true,
    ],
    ["installed, not listed", { kind: "installed", id: "a" }, [], false],
    [
      "removed, still listed",
      { kind: "removed", id: "a" },
      [plugin("a", "running")],
      false,
    ],
    ["removed, gone", { kind: "removed", id: "a" }, [], true],
    [
      "updated, new version",
      { kind: "updated", id: "a", version: "1.1.0" },
      [plugin("a", "running", "1.1.0")],
      true,
    ],
    [
      "updated, old version",
      { kind: "updated", id: "a", version: "1.1.0" },
      [plugin("a", "running", "1.0.0")],
      false,
    ],
    [
      "updated, not listed",
      { kind: "updated", id: "a", version: "1.1.0" },
      [],
      false,
    ],
  ];
  for (const [name, awaiting, items, expected] of cases)
    expect(settled(items, awaiting), name).toBe(expected);
});

test("the list is read again each second while something is awaited or a plugin starts", () => {
  const cases: [string, Plugin[], Awaiting | null, number | false][] = [
    [
      "awaiting an install not listed",
      [],
      { kind: "installed", id: "a" },
      1000,
    ],
    [
      "awaiting an install now listed",
      [plugin("a", "running")],
      { kind: "installed", id: "a" },
      false,
    ],
    ["nothing awaited, a plugin starts", [plugin("b", "starting")], null, 1000],
    [
      "nothing awaited, a plugin restarts",
      [plugin("b", "restarting")],
      null,
      1000,
    ],
    [
      "nothing awaited, every plugin runs",
      [plugin("b", "running")],
      null,
      false,
    ],
    [
      "the awaited install is listed, another starts",
      [plugin("a", "running"), plugin("b", "starting")],
      { kind: "installed", id: "a" },
      1000,
    ],
  ];
  for (const [name, items, awaiting, expected] of cases)
    expect(pollInterval(items, awaiting), name).toBe(expected);
});
