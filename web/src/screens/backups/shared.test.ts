import { expect, test } from "vitest";
import type { BackupItem, BackupLocation, BackupsScreen } from "../../api.gen";
import { joinNames, keepOptions, kindIcon, usable } from "./shared";

const joins: [string[], string][] = [
  [[], ""],
  [["A"], "A"],
  [["A", "B"], "A and B"],
  [["A", "B", "C"], "A, B and C"],
];

test.each(joins)("joinNames(%j) is %j", (names, joined) => {
  expect(joinNames(names)).toBe(joined);
});

test("keepOptions offers the set counts when the current one is among them", () => {
  const options = keepOptions(7);
  expect(options.map(([value]) => value)).toEqual([
    "3",
    "5",
    "7",
    "14",
    "30",
    "60",
    "90",
    "365",
  ]);
  expect(options.filter(([value]) => value === "7")).toHaveLength(1);
  expect(options.find(([value]) => value === "7")?.[1]).toBe("7 backups");
});

test("keepOptions appends a current count the set lacks", () => {
  const options = keepOptions(2);
  expect(options.at(-1)).toEqual(["2", "2 backups"]);
  expect(options.filter(([value]) => value === "2")).toHaveLength(1);
});

const screen = (passphraseSet: boolean) =>
  ({ settings: { passphraseSet } }) as BackupsScreen;
const location = (pluginId: string | null) => ({ pluginId }) as BackupLocation;

const usables: [string, string | null, boolean, boolean][] = [
  ["the local folder without a passphrase", null, false, true],
  ["a plugin's location without a passphrase", "vault.folder", false, false],
  ["a plugin's location with one", "vault.folder", true, true],
];

test.each(usables)("usable: %s", (_name, pluginId, set, want) => {
  expect(usable(location(pluginId), screen(set))).toBe(want);
});

const item = (kind: string, version: string | null) =>
  ({ kind, version }) as BackupItem;

const kinds: [string, string, string | null, string][] = [
  ["an automatic backup", "automatic", null, "repeat"],
  ["a manual backup", "manual", null, "hand"],
  ["one before an update", "automatic", "v0.4.0", "update"],
];

test.each(kinds)("kindIcon: %s", (_name, kind, version, icon) => {
  expect(kindIcon(item(kind, version))).toBe(icon);
});
