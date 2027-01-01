import { expect, test } from "vitest";
import type { Plugin, PluginListing, PluginRelease } from "../../api.gen";
import {
  directorySections,
  listingPath,
  newestStable,
  rememberToken,
  tokenFor,
} from "./directory";

/** A plugin with only what a case sets; the rest is as the server sends a running one. */
const plugin = (id: string, repo: string | null): Plugin => ({
  id,
  name: id,
  version: "1.0.0",
  sdkVersion: null,
  description: null,
  installation: false,
  perUserSettings: false,
  status: "running",
  error: null,
  asks: null,
  added: null,
  revision: "0".repeat(64),
  source: {
    kind: repo === null ? "folder" : "github",
    repo,
    tag: repo === null ? null : "v1.0.0",
    latestTag: null,
    latestVersion: null,
    checkError: null,
    tokenSet: false,
  },
});

/** A listing with only what a case sets. */
const listing = (
  repo: string,
  options: Partial<PluginListing> = {},
): PluginListing => ({
  repo,
  id: "",
  name: repo,
  description: "",
  group: "other",
  ...options,
});

/** A release with only what a case sets. */
const release = (tag: string, prerelease = false): PluginRelease => ({
  tag,
  version: tag.replace(/^v/, ""),
  name: tag,
  prerelease,
});

test("directorySections keeps every listing in group order with empty groups left out", () => {
  const items = [
    listing("acme/other", { group: "other" }),
    listing("acme/prices", { group: "prices" }),
    listing("acme/accounts", { group: "accounts" }),
    listing("acme/backups", { group: "backups" }),
    listing("acme/mystery", { group: "mystery" }),
  ];
  const sections = directorySections(items, "", []);
  expect(sections.map((s) => s.group)).toEqual([
    "prices",
    "backups",
    "accounts",
    "other",
  ]);
  expect(sections.map((s) => s.rows.map((r) => r.listing.repo))).toEqual([
    ["acme/prices"],
    ["acme/backups"],
    ["acme/accounts"],
    ["acme/other", "acme/mystery"],
  ]);
});

test("directorySections matches name, description and repo case-insensitively", () => {
  const items = [
    listing("acme/yahoo", {
      name: "Yahoo Finance",
      description: "Equity search",
    }),
    listing("acme/backup", { name: "S3", description: "Backup copies" }),
    listing("acme/other", { name: "Other", description: "Nothing else" }),
  ];
  const names = (query: string) =>
    directorySections(items, query, []).flatMap((s) =>
      s.rows.map((r) => r.listing.repo),
    );
  expect(names("yah")).toEqual(["acme/yahoo"]);
  expect(names("BACKUP")).toEqual(["acme/backup"]);
  expect(names("  Acme/ ")).toEqual([
    "acme/yahoo",
    "acme/backup",
    "acme/other",
  ]);
  expect(names("  yahoo  ")).toEqual(["acme/yahoo"]);
  expect(names("missing")).toEqual([]);
});

test("directorySections carries the installed plugin of a listing by id or by repo", () => {
  const items = [
    listing("acme/by-id", { id: "alpha", group: "prices" }),
    listing("acme/by-repo", { id: "beta", group: "prices" }),
    listing("acme/uninstalled", { id: "", group: "prices" }),
  ];
  const plugins = [
    plugin("alpha", "elsewhere/alpha"),
    plugin("gamma", "acme/by-repo"),
    plugin("", "elsewhere/empty"),
  ];
  const rows = directorySections(items, "", plugins)[0].rows;
  expect(rows.map((r) => r.installedId)).toEqual(["alpha", "gamma", null]);
});

test("listingPath encodes the owner and the name", () => {
  expect(listingPath("acme/my plugin")).toBe(
    "/settings/plugins/add/acme/my%20plugin",
  );
});

test("tokenFor remembers a token by repo whatever its case", () => {
  expect(tokenFor("acme/unknown")).toBe("");
  rememberToken("Acme/Private", "secret");
  expect(tokenFor("acme/private")).toBe("secret");
});

test("newestStable skips prereleases and is null when there are only prereleases", () => {
  const releases = [
    release("v1.1.0-rc.1", true),
    release("v1.0.0"),
    release("v0.9.0"),
  ];
  expect(newestStable(releases)?.tag).toBe("v1.0.0");
  expect(newestStable([release("v1.1.0-rc.1", true)])).toBeNull();
  expect(newestStable([])).toBeNull();
});
