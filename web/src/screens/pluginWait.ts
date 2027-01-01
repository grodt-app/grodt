import type { Plugin } from "../api.gen";

/** What the Plugins screen waits for: a new plugin listed, a removed one gone, or an updated one's new version. */
export type Awaiting =
  | { kind: "installed"; id: string }
  | { kind: "removed"; id: string }
  | { kind: "updated"; id: string; version: string };

/** Whether items shows what awaiting waits for. */
export function settled(items: Plugin[], awaiting: Awaiting): boolean {
  switch (awaiting.kind) {
    case "installed":
      return items.some((p) => p.id === awaiting.id);
    case "removed":
      return !items.some((p) => p.id === awaiting.id);
    case "updated":
      return (
        items.find((p) => p.id === awaiting.id)?.version === awaiting.version
      );
  }
}

/**
 * How often to read the list again: every second while awaiting something items does not show yet, and while a plugin
 * is starting or restarting; not otherwise.
 */
export function pollInterval(
  items: Plugin[],
  awaiting: Awaiting | null,
): number | false {
  if (awaiting && !settled(items, awaiting)) return 1000;
  return items.some((p) => p.status === "starting" || p.status === "restarting")
    ? 1000
    : false;
}

/** How long the screen asks: the scanner lists a change within about two seconds, and after 15 s it stops. */
export const awaitingFor = 15_000;
