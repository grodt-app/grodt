import { expect, test } from "vitest";
import type { BackupItem } from "../../api.gen";
import { backupsShown } from "./AllBackups";

const backup = (name: string, kind: string, locations: string[]) =>
  ({ name, kind, locations }) as BackupItem;

const automaticLocal = backup("a", "automatic", ["local"]);
const manualLocal = backup("b", "manual", ["local"]);
const manualProbe = backup("c", "manual", ["probe"]);
const bothPlaces = backup("d", "automatic", ["local", "probe"]);
const all = [automaticLocal, manualLocal, manualProbe, bothPlaces];

const cases: [string, string, string | null, BackupItem[]][] = [
  ["all, no location, is all", "all", null, all],
  [
    "automatic keeps only automatic",
    "automatic",
    null,
    [automaticLocal, bothPlaces],
  ],
  [
    "a location keeps only its backups",
    "all",
    "local",
    [automaticLocal, manualLocal, bothPlaces],
  ],
  [
    "automatic at a location keeps both",
    "automatic",
    "local",
    [automaticLocal, bothPlaces],
  ],
];

test.each(cases)("%s", (_name, kind, location, want) => {
  expect(backupsShown(all, kind, location)).toEqual(want);
});
