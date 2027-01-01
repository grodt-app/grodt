import type {
  MarketDataProvider,
  Plugin,
  PluginProvider,
  PluginSetting,
  PluginSource,
} from "../../api.gen";
import { t } from "../../messages";

/** The one action a plugin's page offers in its header. */
export type HeaderAction =
  | { kind: "confirm" }
  | { kind: "enable" }
  | { kind: "update"; tag: string }
  | null;

/** Whether this user may enable, confirm or disable the plugin: not an invalid one. */
export function canToggle(p: Plugin): boolean {
  return p.status !== "invalid";
}

/**
 * The page's header action: Confirm for an updated plugin, Enable for a disabled one, Update to the newest
 * release of a GitHub plugin, or nothing.
 */
export function headerAction(p: Plugin): HeaderAction {
  if (canToggle(p)) {
    if (p.status === "unconfirmed") return { kind: "confirm" };
    if (p.status === "disabled") return { kind: "enable" };
  }
  if (p.source.kind === "github" && p.source.latestTag)
    return { kind: "update", tag: p.source.latestTag };
  return null;
}

/** The page's More menu: Disable while it can be, then for a GitHub plugin its token and its removal. */
export function menuActions(p: Plugin): ("disable" | "token" | "remove")[] {
  const actions: ("disable" | "token" | "remove")[] = [];
  if (canToggle(p) && p.status !== "disabled" && p.status !== "unconfirmed")
    actions.push("disable");
  if (p.source.kind === "github") actions.push("token", "remove");
  return actions;
}

/** What a setting's row says: a secret is only Set or Not set, a plain one its value or Not set. */
export function settingValue(s: PluginSetting): string {
  if (s.secret)
    return t(s.set ? "plugins.page.setting.set" : "plugins.page.setting.unset");
  return s.value ? s.value : t("plugins.page.setting.unset");
}

/** A provider's limits as its row says them: the override where it sets one, else the plugin's own, or no limit. */
export function limitLine(p: PluginProvider): string {
  const perMinute = p.override?.perMinute ?? p.default.perMinute;
  const perDay = p.override?.perDay ?? p.default.perDay;
  const parts = [
    perMinute === null
      ? null
      : t("plugins.limits.minute", { n: String(perMinute) }),
    perDay === null ? null : t("plugins.limits.day", { n: String(perDay) }),
  ].filter((part) => part !== null);
  return parts.length === 0 ? t("plugins.page.limit.none") : parts.join(" · ");
}

/** The labels of the settings a plugin needs and does not have, in order. */
export function missingSettings(s: PluginSetting[]): string[] {
  return s
    .filter((setting) => setting.required && !setting.set)
    .map((setting) => setting.label);
}

/**
 * Where equity search asks this plugin's provider: its 1-based place and how many providers there are, or nothing
 * while there is no order to speak of or the plugin has no provider in it.
 */
export function searchPosition(
  providers: MarketDataProvider[],
  pluginId: string,
): { n: number; count: number } | null {
  if (providers.length < 2) return null;
  const index = providers.findIndex((p) => p.pluginId === pluginId);
  if (index < 0) return null;
  return { n: index + 1, count: providers.length };
}

/**
 * Where a plugin came from: its repository when it was installed from GitHub, or the plugin folder or cache it sits
 * in. Nothing when an answer (such as a browser spec's) does not say.
 */
export function sourceValue(source: PluginSource): string | undefined {
  switch (source.kind) {
    case "github":
      return t("plugins.page.from.github", { repo: source.repo ?? "" });
    case "folder":
      return t("plugins.page.from.folder");
    case "cache":
      return t("plugins.page.from.cache");
    default:
      return undefined;
  }
}
