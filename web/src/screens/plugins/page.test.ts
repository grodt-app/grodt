import { expect, test } from "vitest";
import type {
  MarketDataProvider,
  Plugin,
  PluginProvider,
  PluginSetting,
  PluginSource,
} from "../../api.gen";
import {
  type HeaderAction,
  headerAction,
  limitLine,
  menuActions,
  missingSettings,
  searchPosition,
  settingValue,
  sourceValue,
} from "./page";

/** A plugin with only what a case sets; the rest is as the server sends a running one. */
const plugin = (
  status: string,
  options: {
    installation?: boolean;
    perUserSettings?: boolean;
    source?: Partial<PluginSource>;
  } = {},
): Plugin => ({
  id: "probe",
  name: "Probe",
  version: "1.0.0",
  sdkVersion: null,
  description: null,
  installation: options.installation ?? false,
  perUserSettings: options.perUserSettings ?? false,
  status,
  error: null,
  asks: null,
  added: null,
  revision: "0".repeat(64),
  source: {
    kind: "folder",
    repo: null,
    tag: null,
    latestTag: null,
    latestVersion: null,
    checkError: null,
    tokenSet: false,
    ...options.source,
  },
});

/** A GitHub source with an update to latestTag. */
const github = (latestTag: string | null): Partial<PluginSource> => ({
  kind: "github",
  repo: "owner/repo",
  tag: "v1.0.0",
  latestTag,
  latestVersion: latestTag?.slice(1) ?? null,
});

const headerActions: [string, Plugin, HeaderAction][] = [
  [
    "a disabled plugin for everyone",
    plugin("disabled", { installation: true }),
    { kind: "enable" },
  ],
  ["an unconfirmed plugin", plugin("unconfirmed"), { kind: "confirm" }],
  [
    "an invalid GitHub plugin with an update",
    plugin("invalid", { source: github("v2.0.0") }),
    { kind: "update", tag: "v2.0.0" },
  ],
  [
    "a running GitHub plugin with an update",
    plugin("running", { source: github("v1.3.0") }),
    { kind: "update", tag: "v1.3.0" },
  ],
  ["a running folder plugin", plugin("running"), null],
  [
    "a disabled GitHub plugin with an update",
    plugin("disabled", { source: github("v2.0.0") }),
    { kind: "enable" },
  ],
];

test.each(headerActions)("headerAction: %s", (_name, p, want) => {
  expect(headerAction(p)).toEqual(want);
});

const menuActionCases: [string, Plugin, ("disable" | "token" | "remove")[]][] =
  [
    [
      "a running GitHub plugin",
      plugin("running", { source: github(null) }),
      ["disable", "token", "remove"],
    ],
    ["a running folder plugin", plugin("running"), ["disable"]],
    [
      "a disabled GitHub plugin",
      plugin("disabled", { source: github(null) }),
      ["token", "remove"],
    ],
    [
      "an invalid GitHub plugin",
      plugin("invalid", { source: github(null) }),
      ["token", "remove"],
    ],
    ["an unconfirmed folder plugin", plugin("unconfirmed"), []],
  ];

test.each(menuActionCases)("menuActions: %s", (_name, p, want) => {
  expect(menuActions(p)).toEqual(want);
});

const setting = (changes: Partial<PluginSetting>): PluginSetting => ({
  key: "apiKey",
  label: "API key",
  secret: false,
  required: false,
  set: false,
  value: null,
  ...changes,
});

const settingValues: [string, PluginSetting, string][] = [
  ["a secret that is set", setting({ secret: true, set: true }), "Set"],
  [
    "a secret that is not set",
    setting({ secret: true, set: false }),
    "Not set",
  ],
  ["a plain value", setting({ value: "eu-west-1" }), "eu-west-1"],
  ["a plain null", setting({ value: null }), "Not set"],
  ["a plain empty value", setting({ value: "" }), "Not set"],
];

test.each(settingValues)("settingValue: %s", (_name, s, want) => {
  expect(settingValue(s)).toBe(want);
});

const provider = (changes: Partial<PluginProvider>): PluginProvider => ({
  name: "example-api",
  default: { perMinute: 60, perDay: 2000 },
  override: null,
  ...changes,
});

const limitLines: [string, PluginProvider, string][] = [
  [
    "default limits without an override",
    provider({}),
    "60 a minute · 2000 a day",
  ],
  [
    "an override of the day only",
    provider({
      name: "example-api",
      default: { perMinute: 5, perDay: 25 },
      override: { perMinute: null, perDay: 20 },
    }),
    "5 a minute · 20 a day",
  ],
  [
    "no limits at all",
    provider({ default: { perMinute: null, perDay: null } }),
    "No limit",
  ],
  [
    "a day limit only",
    provider({ default: { perMinute: null, perDay: 25 } }),
    "25 a day",
  ],
];

test.each(limitLines)("limitLine: %s", (_name, p, want) => {
  expect(limitLine(p)).toBe(want);
});

test("missingSettings names the required settings that are not set, in order", () => {
  const settings = [
    setting({ key: "apiKey", label: "API key", required: true, set: false }),
    setting({
      key: "region",
      label: "Region",
      required: false,
      set: false,
    }),
    setting({ key: "bucket", label: "Bucket", required: true, set: true }),
  ];
  expect(missingSettings(settings)).toEqual(["API key"]);
});

const marketProvider = (id: string): MarketDataProvider => ({
  id,
  pluginId: id,
  name: id,
});

const positions: [
  string,
  MarketDataProvider[],
  string,
  { n: number; count: number } | null,
][] = [
  [
    "the second of two providers",
    [marketProvider("a"), marketProvider("b")],
    "b",
    { n: 2, count: 2 },
  ],
  ["a single provider", [marketProvider("a")], "a", null],
  [
    "a plugin with no provider",
    [marketProvider("a"), marketProvider("b")],
    "c",
    null,
  ],
];

test.each(positions)("searchPosition: %s", (_name, providers, id, want) => {
  expect(searchPosition(providers, id)).toEqual(want);
});

const sources: [string, string, string | undefined][] = [
  ["a GitHub plugin", "github", "GitHub · grodt-app/plugin-probe"],
  ["a plugin in the plugin folder", "folder", "The plugin folder"],
  ["a plugin in the plugin cache", "cache", "The plugin cache"],
  ["an answer that says nothing", "", undefined],
];

test.each(sources)("sourceValue: %s", (_name, kind, want) => {
  expect(
    sourceValue({
      kind,
      repo: kind === "github" ? "grodt-app/plugin-probe" : null,
      tag: null,
      latestTag: null,
      latestVersion: null,
      checkError: null,
      tokenSet: false,
    }),
  ).toBe(want);
});
