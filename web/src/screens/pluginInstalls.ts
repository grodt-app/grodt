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
 * Installs the newest stable release of repo from GitHub, with password, and enables it: the plugin is asked for
 * every second for up to 30 tries, until it is listed and no longer unavailable.
 */
export async function installAndEnable(
  io: Io,
  repo: string,
  token: string,
  password: string,
): Promise<void> {
  const found = await io.api<PluginReleases>(
    "POST",
    "/api/v1/plugin-installs/releases",
    { repo, token },
  );
  const release = found.releases.find((r) => !r.prerelease);
  if (!release) throw new Error(t("onboarding.prices.none"));
  const { tag } = release;
  const preview = await io.api<PluginPreview>(
    "POST",
    "/api/v1/plugin-installs/preview",
    { repo, tag, token },
  );
  const installed = await io.api<PluginInstall>(
    "POST",
    "/api/v1/plugin-installs",
    { repo, tag, token, sha256: preview.sha256, password },
  );
  let item: Plugin | undefined;
  for (let i = 0; i < 30 && !item; i++) {
    const list = await io.api<List<Plugin>>("GET", "/api/v1/plugins");
    item = list.items.find(
      (p) => p.id === installed.id && p.status !== "unavailable",
    );
    if (!item) await io.sleep(1000);
  }
  if (!item) throw new Error(t("onboarding.prices.notReady"));
  await io.api<Plugin>("POST", `/api/v1/plugins/${item.id}/enable`, {
    acknowledged: true,
    revision: item.revision,
  });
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
