import { useSyncExternalStore } from "react";

// A router of our own: the browser's history API and a path pattern matcher. Enough for nested
// screens such as /accounts/:id and for the back button.

function subscribe(onChange: () => void) {
  addEventListener("popstate", onChange);
  return () => removeEventListener("popstate", onChange);
}

/** The current path, re-rendering on every navigation and on the back and forward buttons. */
export function usePath(): string {
  return useSyncExternalStore(
    subscribe,
    () => location.pathname,
    () => "/",
  );
}

/** The query string of the current address, such as "?type=fee", re-rendering as usePath does. */
export function useSearch(): string {
  return useSyncExternalStore(
    subscribe,
    () => location.search,
    () => "",
  );
}

/** Goes to the address to; replace puts it in place of the current one in the history, as after a deletion. */
export function navigate(to: string, replace = false) {
  if (replace) history.replaceState(null, "", to);
  else history.pushState(null, "", to);
  dispatchEvent(new PopStateEvent("popstate"));
  scrollTo(0, 0);
}

/** The parameters of path under pattern ("/accounts/:id" gives { id }), or null when it does not match. */
export function match(
  pattern: string,
  path: string,
): Record<string, string> | null {
  const want = pattern.split("/");
  const got = (path.length > 1 ? path.replace(/\/$/, "") : path).split("/");
  if (want.length !== got.length) return null;
  const params: Record<string, string> = {};
  for (const [i, part] of want.entries()) {
    if (part.startsWith(":") && got[i] !== "") {
      try {
        params[part.slice(1)] = decodeURIComponent(got[i]);
      } catch {
        return null; // a malformed escape such as "%E0"
      }
    } else if (part !== got[i]) return null;
  }
  return params;
}
