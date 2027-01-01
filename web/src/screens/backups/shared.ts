import type { IconName } from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import type { BackupItem, BackupLocation, BackupsScreen } from "../../api.gen";
import { type MessageKey, t } from "../../messages";
import { screenQuery } from "../../queries";

/** The key the Backups screen's answer is cached under. */
export const backupsKey = screenQuery("backups").queryKey;

/** The Backups screen, asked again each second while a backup runs. */
export function useBackupsScreen() {
  return useQuery({
    ...screenQuery<BackupsScreen>("backups"),
    refetchInterval: (q) => (q.state.data?.busy ? 1000 : false),
  });
}

/** Whether the location can take a backup: the local folder, or any location once a passphrase is set. */
export function usable(l: BackupLocation, screen: BackupsScreen): boolean {
  return l.pluginId === null || screen.settings.passphraseSet;
}

/** The icon of a location's kind: a disk for the local folder, a cloud for one off this server. */
export function locationIcon(l: BackupLocation): IconName {
  return l.pluginId === null ? "disk" : "cloud";
}

const stateNames: Record<string, MessageKey> = {
  ready: "backups.state.ready",
  needs_setup: "backups.state.needsSetup",
  not_running: "backups.state.notRunning",
  not_writable: "backups.state.notWritable",
  unavailable: "backups.state.unavailable",
};

/** A location's state as the screen says it. */
export function stateLabel(state: string): string {
  return t(stateNames[state] ?? "backups.state.ready");
}

/** The icon of a backup: an update for one made before an update, a repeat for automatic, a hand for manual. */
export function kindIcon(item: BackupItem): IconName {
  if (item.version !== null) return "update";
  return item.kind === "manual" ? "hand" : "repeat";
}

/** The names of the locations ids, in order, an unknown id as itself. */
export function locationNames(ids: string[], screen: BackupsScreen): string[] {
  return ids.map((id) => screen.locations.find((l) => l.id === id)?.name ?? id);
}

/** Names joined as a sentence lists them: "A", "A and B", "A, B and C". */
export function joinNames(names: string[]): string {
  if (names.length <= 1) return names[0] ?? "";
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
}

/** The keep counts a location offers, with its own when it is another: the newest 3, 5, 7, 14, 30, 60, 90 or 365. */
export function keepOptions(current: number): [string, string][] {
  const counts = [3, 5, 7, 14, 30, 60, 90, 365];
  if (!counts.includes(current)) counts.push(current);
  return counts.map((count) => [
    String(count),
    t("backups.location.keepOption", { count: String(count) }),
  ]);
}
