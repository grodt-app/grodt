import { expect, test } from "vitest";
import type { PluginPreview } from "../api.gen";
import { t } from "../messages";
import {
  type Io,
  installAndEnable,
  installPreviewed,
  runUpdateCheck,
} from "./pluginInstalls";

/** A call the fake API recorded: its method, its path and its body. */
type Call = [string, string, unknown];

/**
 * A fake API: it records each call, and answers a path's calls with its queued answers in order, the last one for
 * good.
 */
function fakeApi(answers: Record<string, unknown[]>) {
  const calls: Call[] = [];
  const api = (async (method: string, path: string, body?: unknown) => {
    calls.push([method, path, body]);
    const queue = answers[path] ?? [];
    const answer = queue.length > 1 ? queue.shift() : queue[0];
    if (answer === undefined)
      throw new Error(`no answer for ${method} ${path}`);
    if (answer instanceof Error) throw answer;
    return answer;
  }) as unknown as Io["api"];
  return { api, calls };
}

/** A fake io: the API given, and a clock that sleep moves on, recording each wait. */
function fakeIo(api: Io["api"]) {
  let time = 0;
  const slept: number[] = [];
  const io: Io = {
    api,
    sleep: async (ms) => {
      slept.push(ms);
      time += ms;
    },
    now: () => time,
  };
  return { io, slept };
}

const repo = "grodt-app/plugin-yahoo";
const token = "tok";

/** A release of the plugin, stable or not. */
const release = (prerelease: boolean) => ({
  tag: "v1.0.0",
  version: "1.0.0",
  name: "Yahoo Finance",
  prerelease,
});

/** What the install asks the API, and gets back, before it polls the plugin list. */
const beforePolling = {
  "/api/v1/plugin-installs/releases": [
    { releases: [{ ...release(true), tag: "v0.5.0-beta" }, release(false)] },
  ],
  "/api/v1/plugin-installs/preview": [
    { repo, tag: "v1.0.0", version: "1.0.0", sha256: "abc" },
  ],
  "/api/v1/plugin-installs": [
    { id: "yahoo", repo, tag: "v1.0.0", version: "1.0.0", tokenSet: true },
  ],
};

test("installAndEnable refuses when every release is a prerelease", async () => {
  const { api, calls } = fakeApi({
    "/api/v1/plugin-installs/releases": [
      {
        releases: [
          { ...release(true), tag: "v0.5.0-beta" },
          { ...release(true), tag: "v0.6.0-beta" },
        ],
      },
    ],
  });
  const { io } = fakeIo(api);
  await expect(installAndEnable(io, repo, token)).rejects.toThrow(
    t("onboarding.prices.none"),
  );
  expect(calls).toEqual([
    ["POST", "/api/v1/plugin-installs/releases", { repo, token }],
  ]);
});

test("installAndEnable installs the first stable release and enables the plugin it lists", async () => {
  const { api, calls } = fakeApi({
    ...beforePolling,
    "/api/v1/plugins": [
      { items: [] },
      { items: [{ id: "yahoo", status: "unavailable" }] },
      { items: [{ id: "yahoo", status: "running", revision: 7 }] },
    ],
    "/api/v1/plugins/yahoo/enable": [{ id: "yahoo", status: "running" }],
  });
  const { io, slept } = fakeIo(api);
  await installAndEnable(io, repo, token);
  expect(calls).toEqual([
    ["POST", "/api/v1/plugin-installs/releases", { repo, token }],
    ["POST", "/api/v1/plugin-installs/preview", { repo, tag: "v1.0.0", token }],
    [
      "POST",
      "/api/v1/plugin-installs",
      { repo, tag: "v1.0.0", token, sha256: "abc" },
    ],
    ["GET", "/api/v1/plugins", undefined],
    ["GET", "/api/v1/plugins", undefined],
    ["GET", "/api/v1/plugins", undefined],
    [
      "POST",
      "/api/v1/plugins/yahoo/enable",
      { acknowledged: true, revision: 7 },
    ],
  ]);
  expect(slept).toEqual([1000, 1000]);
});

test("installAndEnable gives up when the plugin is never listed", async () => {
  const { api, calls } = fakeApi({
    ...beforePolling,
    "/api/v1/plugins": [{ items: [] }],
  });
  const { io, slept } = fakeIo(api);
  await expect(installAndEnable(io, repo, token)).rejects.toThrow(
    t("onboarding.prices.notReady"),
  );
  const lists = calls.filter(
    ([method, path]) => method === "GET" && path === "/api/v1/plugins",
  );
  expect(lists).toHaveLength(30);
  expect(slept).toHaveLength(30);
  expect(calls.some(([, path]) => path.endsWith("/enable"))).toBe(false);
});

/** A preview of the plugin to install. */
const preview: PluginPreview = {
  repo,
  tag: "v1.0.0",
  version: "1.0.0",
  sha256: "abc",
  id: "yahoo",
  name: "Yahoo Finance",
  description: "",
  installation: true,
  asks: {
    settings: [],
    jobs: [],
    providers: [],
    marketDataProviders: [],
    collections: [],
    instrumentKinds: [],
    backupDestinations: [],
    privateNetwork: false,
  },
  added: null,
  notes: "",
};

test("installPreviewed enables the plugin it lists on the second poll", async () => {
  const { api, calls } = fakeApi({
    "/api/v1/plugin-installs": beforePolling["/api/v1/plugin-installs"],
    "/api/v1/plugins": [
      { items: [] },
      { items: [{ id: "yahoo", status: "running", revision: 9 }] },
    ],
    "/api/v1/plugins/yahoo/enable": [{ id: "yahoo", status: "running" }],
  });
  const { io, slept } = fakeIo(api);
  await expect(installPreviewed(io, preview, token)).resolves.toEqual({
    id: "yahoo",
    enabled: true,
  });
  expect(calls).toEqual([
    [
      "POST",
      "/api/v1/plugin-installs",
      { repo, tag: "v1.0.0", token, sha256: "abc" },
    ],
    ["GET", "/api/v1/plugins", undefined],
    ["GET", "/api/v1/plugins", undefined],
    [
      "POST",
      "/api/v1/plugins/yahoo/enable",
      { acknowledged: true, revision: 9 },
    ],
  ]);
  expect(slept).toEqual([1000]);
});

test("installPreviewed returns enabled false when the plugin is never listed", async () => {
  const { api, calls } = fakeApi({
    "/api/v1/plugin-installs": beforePolling["/api/v1/plugin-installs"],
    "/api/v1/plugins": [{ items: [] }],
  });
  const { io, slept } = fakeIo(api);
  await expect(installPreviewed(io, preview, token)).resolves.toEqual({
    id: "yahoo",
    enabled: false,
  });
  const lists = calls.filter(
    ([method, path]) => method === "GET" && path === "/api/v1/plugins",
  );
  expect(lists).toHaveLength(30);
  expect(slept).toHaveLength(30);
  expect(calls.some(([, path]) => path.endsWith("/enable"))).toBe(false);
});

test("installPreviewed returns enabled false when enable throws", async () => {
  const { api } = fakeApi({
    "/api/v1/plugin-installs": beforePolling["/api/v1/plugin-installs"],
    "/api/v1/plugins": [
      { items: [{ id: "yahoo", status: "disabled", revision: 3 }] },
    ],
    "/api/v1/plugins/yahoo/enable": [new Error("enable failed")],
  });
  const { io } = fakeIo(api);
  await expect(installPreviewed(io, preview, token)).resolves.toEqual({
    id: "yahoo",
    enabled: false,
  });
});

test("runUpdateCheck reads the plugins again until the run is done", async () => {
  const { api, calls } = fakeApi({
    "/api/v1/jobs/plugin-updates/run": [{ id: "r1", state: "queued" }],
    "/api/v1/jobs/plugin-updates/runs": [
      { items: [{ id: "r1", state: "running" }] },
      { items: [{ id: "r1", state: "succeeded" }] },
    ],
  });
  const { io, slept } = fakeIo(api);
  let refetched = 0;
  await runUpdateCheck(io, async () => {
    refetched += 1;
  });
  expect(refetched).toBe(2);
  expect(calls).toEqual([
    ["POST", "/api/v1/jobs/plugin-updates/run", undefined],
    ["GET", "/api/v1/jobs/plugin-updates/runs", undefined],
    ["GET", "/api/v1/jobs/plugin-updates/runs", undefined],
  ]);
  expect(slept).toEqual([1000]);
});

test("runUpdateCheck stops once 30 seconds have passed", async () => {
  const { api, calls } = fakeApi({
    "/api/v1/jobs/plugin-updates/run": [{ id: "r1", state: "queued" }],
    "/api/v1/jobs/plugin-updates/runs": [
      { items: [{ id: "r1", state: "running" }] },
    ],
  });
  const { io, slept } = fakeIo(api);
  let refetched = 0;
  await runUpdateCheck(io, async () => {
    refetched += 1;
  });
  expect(refetched).toBe(30);
  expect(slept).toHaveLength(30);
  expect(io.now()).toBe(30_000);
  const runs = calls.filter(
    ([, path]) => path === "/api/v1/jobs/plugin-updates/runs",
  );
  expect(runs).toHaveLength(30);
});

test("runUpdateCheck returns when the run is not listed", async () => {
  const { api, calls } = fakeApi({
    "/api/v1/jobs/plugin-updates/run": [{ id: "r1", state: "queued" }],
    "/api/v1/jobs/plugin-updates/runs": [{ items: [] }],
  });
  const { io, slept } = fakeIo(api);
  let refetched = 0;
  await runUpdateCheck(io, async () => {
    refetched += 1;
  });
  expect(refetched).toBe(1);
  expect(slept).toEqual([]);
  expect(calls).toHaveLength(2);
});
