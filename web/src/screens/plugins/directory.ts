import type { IconName } from "@grodt/piggybank";
import type { Plugin, PluginListing, PluginRelease } from "../../api.gen";
import type { MessageKey } from "../../messages";

/** The groups the plugin directory shows, in order. */
export type DirectoryGroup = "prices" | "backups" | "accounts" | "other";

/** The groups in the order their sections are shown. */
export const groupOrder: DirectoryGroup[] = [
  "prices",
  "backups",
  "accounts",
  "other",
];

/** The message key of a group's title. */
export function groupTitle(group: DirectoryGroup): MessageKey {
  return `plugins.add.group.${group}` as MessageKey;
}

/** The icon of a group's rows. */
export function groupIcon(group: DirectoryGroup): IconName {
  switch (group) {
    case "prices":
      return "search";
    case "backups":
      return "cloud";
    case "accounts":
      return "folder";
    case "other":
      return "puzzle";
  }
}

/** The id of the installed plugin a listing names, by its id or by its repository, or null when none is installed. */
export function installedIdOf(
  listing: PluginListing,
  plugins: Plugin[],
): string | null {
  const repo = listing.repo.toLowerCase();
  const found = plugins.find(
    (p) =>
      (listing.id !== "" && p.id === listing.id) ||
      (p.source.repo ?? "").toLowerCase() === repo,
  );
  return found?.id ?? null;
}

/** The directory's sections for a query: matching listings in group order, empty groups left out. */
export function directorySections(
  items: PluginListing[],
  query: string,
  plugins: Plugin[],
): {
  group: DirectoryGroup;
  rows: { listing: PluginListing; installedId: string | null }[];
}[] {
  const needle = query.trim().toLowerCase();
  const matching = items.filter(
    (item) =>
      needle === "" ||
      item.name.toLowerCase().includes(needle) ||
      item.description.toLowerCase().includes(needle) ||
      item.repo.toLowerCase().includes(needle),
  );
  return groupOrder
    .map((group) => ({
      group,
      rows: matching
        .filter((listing) =>
          group === "other"
            ? !["prices", "backups", "accounts"].includes(listing.group)
            : listing.group === group,
        )
        .map((listing) => ({
          listing,
          installedId: installedIdOf(listing, plugins),
        })),
    }))
    .filter((section) => section.rows.length > 0);
}

/** The page of a listing: the add screen at the listing's repository. */
export function listingPath(repo: string): string {
  const [owner, name = ""] = repo.split("/");
  return `/settings/plugins/add/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`;
}

/** Tokens of private repositories, by lower-cased repository, for the session only. */
const tokens = new Map<string, string>();

/** Remembers a repository's token while the app is open. */
export function rememberToken(repo: string, token: string) {
  tokens.set(repo.toLowerCase(), token);
}

/** The token remembered for a repository, or "" when none is. */
export function tokenFor(repo: string): string {
  return tokens.get(repo.toLowerCase()) ?? "";
}

/** The newest stable release of a repository, which lists its releases newest first, or null when none is. */
export function newestStable(releases: PluginRelease[]): PluginRelease | null {
  return releases.find((r) => !r.prerelease) ?? null;
}
