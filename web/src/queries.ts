import { type QueryClient, queryOptions } from "@tanstack/react-query";
import { api } from "./api";
import type {
  Account,
  Brokerage,
  Instrument,
  List,
  Me,
  PlanLine,
  PluginUI,
  Portfolio,
} from "./api.gen";

/** The logged-in user. App shows a screen only once it knows them, so a screen's query is answered from the cache. */
export const meQuery = {
  queryKey: ["me"],
  queryFn: () => api<Me>("GET", "/api/v1/me"),
};

/** The user's accounts. */
export const accountsQuery = {
  queryKey: ["accounts"],
  queryFn: () => api<List<Account>>("GET", "/api/v1/accounts"),
};

/** The user's brokerages. */
export const brokeragesQuery = {
  queryKey: ["brokerages"],
  queryFn: () => api<List<Brokerage>>("GET", "/api/v1/brokerages"),
};

/** The user's portfolios, in their order. */
export const portfoliosQuery = {
  queryKey: ["portfolios"],
  queryFn: () => api<List<Portfolio>>("GET", "/api/v1/portfolios"),
};

/** The user's plan lines, in plan order. */
export const planLinesQuery = {
  queryKey: ["plan-lines"],
  queryFn: () => api<List<PlanLine>>("GET", "/api/v1/plan-lines"),
};

/** What the plugins the user enabled add to the app's places, such as Add transaction's entries. Under "plugins", so
 * that enabling or disabling one refreshes it. */
export const pluginUIQuery = {
  queryKey: ["plugins", "ui"],
  queryFn: () => api<PluginUI>("GET", "/api/v1/ui"),
};

/** The instruments the user can pick. */
export const instrumentsQuery = {
  queryKey: ["instruments"],
  queryFn: () => api<List<Instrument>>("GET", "/api/v1/instruments"),
};

/** One instrument. */
export function instrumentQuery(id: string) {
  return {
    queryKey: ["instruments", id],
    queryFn: () =>
      api<Instrument>("GET", `/api/v1/instruments/${encodeURIComponent(id)}`),
  };
}

/** The URL of a screen: its path, given already encoded, with its query when it has params. */
export function screenUrl(
  path: string,
  params: Record<string, string> = {},
): string {
  const query = new URLSearchParams(params).toString();
  return `/api/v1/screens/${path}${query ? `?${query}` : ""}`;
}

/** The params of a screen's key without its chart range, as a string that compares them by content. */
const withoutRange = (params: unknown) =>
  JSON.stringify(
    Object.entries((params ?? {}) as Record<string, string>)
      .filter(([key]) => key !== "range")
      .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)),
  );

/** Whether keys a and b name the same screen (path) and their params are equal once `range` is removed. */
export function sameScreenButRange(
  a: readonly unknown[],
  b: readonly unknown[],
): boolean {
  return (
    a[0] === "screens" &&
    b[0] === "screens" &&
    a[1] === b[1] &&
    withoutRange(a[2]) === withoutRange(b[2])
  );
}

/**
 * A screen's one request: its key and URL from its path and params, and its previous answer as the placeholder while
 * only the range changed, so that the old chart stays until the new one arrives.
 */
export function screenQuery<T>(
  path: string,
  params: Record<string, string> = {},
) {
  const key = ["screens", path, params] as const;
  return queryOptions({
    queryKey: key,
    queryFn: () => api<T>("GET", screenUrl(path, params)),
    placeholderData: (previous, previousQuery) =>
      previousQuery && sameScreenButRange(previousQuery.queryKey, key)
        ? previous
        : undefined,
  });
}

/** Asks again for every query under one of keys. */
const refetch = (queryClient: QueryClient, keys: string[]) =>
  Promise.all(
    keys.map((key) => queryClient.invalidateQueries({ queryKey: [key] })),
  );

/**
 * After a write of a transaction: the screens, the held quantities, and the counts of transactions that accounts and
 * portfolios carry.
 */
export const refetchLedger = (queryClient: QueryClient) =>
  refetch(queryClient, ["accounts", "portfolios", "holdings", "screens"]);

/**
 * After any write to a brokerage or an account: every brokerage and account on screen, and Home; a change to an
 * account changes its brokerage's count of accounts too.
 */
export const refetchLists = (queryClient: QueryClient) =>
  refetch(queryClient, ["brokerages", "accounts", "screens"]);

/** After any write to a portfolio: the list, each one and Home. */
export const refetchPortfolios = (queryClient: QueryClient) =>
  refetch(queryClient, ["portfolios", "screens"]);

/** After any write to a plan line: the plan and Home. */
export const refetchPlan = (queryClient: QueryClient) =>
  refetch(queryClient, ["plan-lines", "screens"]);

/** After the user renames an instrument or changes its stock share: the pickers and every screen. */
export const refetchInstruments = (queryClient: QueryClient) =>
  refetch(queryClient, ["instruments", "screens"]);

/**
 * After a write to a split: every figure it changes, the instruments (its effect) and the screens.
 */
export const refetchSplits = (queryClient: QueryClient) =>
  refetch(queryClient, [
    "accounts",
    "portfolios",
    "holdings",
    "instruments",
    "screens",
  ]);

/** After any write to a plugin: its list. */
export const refetchPlugins = (queryClient: QueryClient) =>
  refetch(queryClient, ["plugins"]);

/**
 * After deleting an account or a portfolio: their transactions moved, lost their portfolio or are gone, so every list
 * and sum of cash changes.
 */
export const refetchEverything = (queryClient: QueryClient) =>
  queryClient.invalidateQueries();
