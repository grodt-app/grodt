import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect } from "react";
import { api } from "../../api";
import type { List as ApiList, Plugin } from "../../api.gen";
import {
  type Awaiting,
  awaitingFor,
  pollInterval,
  settled,
} from "../pluginWait";

/** The value both screens share: what the last change waits for, in the cache so that it survives navigation. */
const awaitingQuery = {
  queryKey: ["plugin-awaiting"],
  queryFn: () => null,
  staleTime: Infinity,
  gcTime: Infinity,
};

/**
 * The plugin list, shared by the list and a plugin's page: its query, which reads itself again while a plugin starts
 * or a change it does not show yet is awaited, its items, and the way to start or end that wait.
 */
export function usePluginList() {
  const queryClient = useQueryClient();
  const awaiting = useQuery<Awaiting | null>(awaitingQuery).data ?? null;
  const setAwaiting = useCallback(
    (next: Awaiting | null) =>
      queryClient.setQueryData<Awaiting | null>(["plugin-awaiting"], next),
    [queryClient],
  );
  const plugins = useQuery({
    queryKey: ["plugins"],
    queryFn: () => api<ApiList<Plugin>>("GET", "/api/v1/plugins"),
    refetchInterval: (q) => pollInterval(q.state.data?.items ?? [], awaiting),
  });
  const items = plugins.data?.items ?? [];
  useEffect(() => {
    if (awaiting && settled(items, awaiting)) setAwaiting(null);
  }, [awaiting, items, setAwaiting]);
  useEffect(() => {
    if (!awaiting) return;
    const timer = setTimeout(() => setAwaiting(null), awaitingFor);
    return () => clearTimeout(timer);
  }, [awaiting, setAwaiting]);
  return { plugins, items, setAwaiting, awaiting };
}
