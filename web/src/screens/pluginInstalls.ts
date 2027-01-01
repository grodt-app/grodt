import { api } from "../api";
import type {
  JobRun,
  List,
  Plugin,
  PluginInstall,
  PluginPreview,
  PluginReleases,
} from "../api.gen";
import { t } from "../messages";
import { newestStable } from "./plugins/directory";

/** What the plugin install and the update check need from outside: the API, waiting, and the clock. */
export type Io = {
  api: typeof api;
  sleep: (ms: number) => Promise<void>;
  now: () => number;
};

/** The app's own: the API as it is, waiting in real time, and the real clock. */
export const browserIo: Io = {
  api,
  sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
  now: () => Date.now(),
};

/**
 * Installs a previewed release from GitHub and enables it: the plugin is asked for every second
 * for up to 30 tries, until it is listed and no longer unavailable. enabled is false when it is
 * never listed or enabling it fails, and the install still stands.
 */
export async function installPreviewed(
  io: Io,
  preview: PluginPreview,
  token: string,
): Promise<{ id: string; enabled: boolean }> {
  const installed = await io.api<PluginInstall>(
    "POST",
    "/api/v1/plugin-installs",
    { repo: preview.repo, tag: preview.tag, token, sha256: preview.sha256 },
  );
  let item: Plugin | undefined;
  for (let i = 0; i < 30 && !item; i++) {
    const list = await io.api<List<Plugin>>("GET", "/api/v1/plugins");
    item = list.items.find(
      (p) => p.id === installed.id && p.status !== "unavailable",
    );
    if (!item) await io.sleep(1000);
  }
  if (!item) return { id: installed.id, enabled: false };
  try {
    await io.api<Plugin>("POST", `/api/v1/plugins/${item.id}/enable`, {
      acknowledged: true,
      revision: item.revision,
    });
  } catch {
    return { id: installed.id, enabled: false };
  }
  return { id: installed.id, enabled: true };
}

/**
 * Installs the newest stable release of repo from GitHub and enables it, throwing when it is not
 * ready to enable.
 */
export async function installAndEnable(
  io: Io,
  repo: string,
  token: string,
): Promise<void> {
  const found = await io.api<PluginReleases>(
    "POST",
    "/api/v1/plugin-installs/releases",
    { repo, token },
  );
  const release = newestStable(found.releases);
  if (!release) throw new Error(t("onboarding.prices.none"));
  const { tag } = release;
  const preview = await io.api<PluginPreview>(
    "POST",
    "/api/v1/plugin-installs/preview",
    { repo, tag, token },
  );
  const { enabled } = await installPreviewed(io, preview, token);
  if (!enabled) throw new Error(t("onboarding.prices.notReady"));
}

/**
 * Runs the plugin updates check now: the plugins are read again each second until the run is no longer queued,
 * running or waiting, or 30 seconds pass.
 */
export async function runUpdateCheck(
  io: Io,
  refetch: () => Promise<unknown>,
): Promise<void> {
  const run = await io.api<JobRun>("POST", "/api/v1/jobs/plugin-updates/run");
  const deadline = io.now() + 30_000;
  while (io.now() < deadline) {
    await refetch();
    const runs = await io.api<List<JobRun>>(
      "GET",
      "/api/v1/jobs/plugin-updates/runs",
    );
    const state = runs.items.find((r) => r.id === run.id)?.state;
    if (state !== "queued" && state !== "running" && state !== "waiting")
      return;
    await io.sleep(1000);
  }
}
