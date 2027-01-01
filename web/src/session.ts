import type { QueryClient } from "@tanstack/react-query";
import type { Me } from "./api.gen";

/**
 * A login starts from no cached data but who is logged in and whether setup is needed, which the app is watching: a
 * session that ended without Log out must not show its user's figures to the next.
 */
export function startSession(queryClient: QueryClient, me: Me): void {
  queryClient.removeQueries({
    predicate: (q) => q.queryKey[0] !== "me" && q.queryKey[0] !== "setup",
  });
  queryClient.setQueryData(["me"], me);
}
