import { expect, test } from "vitest";
import type { ServerUpdate } from "../api.gen";
import { versionStatus } from "./versionStatus";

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

const ui = (
  over: Partial<{
    busy: boolean;
    checking: boolean;
    timedOut: boolean;
    tag: string;
  }> = {},
) => ({ busy: false, checking: false, timedOut: false, tag: "", ...over });

test("rule 1: timed out says Grodt is not back yet", () => {
  expect(versionStatus(update(), ui({ timedOut: true }))).toEqual({
    headline: "Grodt is not back yet",
    under: { kind: "muted", text: "Reload this page in a minute." },
    slot: "none",
  });
});

test("rule 2: busy says it is updating to the tag with a spinner", () => {
  expect(versionStatus(update(), ui({ busy: true, tag: "v0.20.0" }))).toEqual({
    headline: "Updating to v0.20.0…",
    under: {
      kind: "muted",
      text: "Grodt restarts and is back in about a minute.",
    },
    slot: "spinner",
  });
});

test("rule 3: checking says so with a spinner", () => {
  expect(versionStatus(update(), ui({ checking: true }))).toEqual({
    headline: "Checking for updates…",
    under: { kind: "none" },
    slot: "spinner",
  });
});

test("rule 4: a newer release shows its tag, what's new link and update button", () => {
  expect(
    versionStatus(
      update({
        latest: { tag: "v0.20.0", url: "https://example.test/r" },
      }),
      ui(),
    ),
  ).toEqual({
    headline: "Grodt v0.20.0 is available",
    under: { kind: "whatsNew", url: "https://example.test/r" },
    slot: "update",
  });
});

test("rule 5: a failed check shows the error with retry", () => {
  expect(
    versionStatus(
      update({ checkError: "Grodt could not reach GitHub." }),
      ui(),
    ),
  ).toEqual({
    headline: "Could not check for updates",
    under: { kind: "muted", text: "Grodt could not reach GitHub." },
    slot: "retry",
  });
});

test("rule 6: a checked up-to-date version shows when it was checked", () => {
  expect(versionStatus(update({ checked: "Today 15:45" }), ui())).toEqual({
    headline: "Up to date",
    under: { kind: "muted", text: "Checked Today 15:45" },
    slot: "none",
  });
});

test("rule 7: otherwise it says it is not checked yet", () => {
  expect(versionStatus(update(), ui())).toEqual({
    headline: "Not checked yet",
    under: { kind: "none" },
    slot: "none",
  });
});

test("precedence: checking beats a known release", () => {
  expect(
    versionStatus(
      update({
        latest: { tag: "v0.20.0", url: "https://example.test/r" },
      }),
      ui({ checking: true }),
    ),
  ).toEqual({
    headline: "Checking for updates…",
    under: { kind: "none" },
    slot: "spinner",
  });
});

test("precedence: a known release beats a failed check", () => {
  expect(
    versionStatus(
      update({
        latest: { tag: "v0.20.0", url: "https://example.test/r" },
        checkError: "Grodt could not reach GitHub.",
      }),
      ui(),
    ),
  ).toEqual({
    headline: "Grodt v0.20.0 is available",
    under: { kind: "whatsNew", url: "https://example.test/r" },
    slot: "update",
  });
});
