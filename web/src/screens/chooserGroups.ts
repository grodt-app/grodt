import type { Type } from "./transactionTypes";

/** The groups the transaction chooser opens on: the core's cash types, its investment types, and the plugins' entries. */
export type Group = "cash" | "investments" | "plugins";

/** The core types a group holds, in order; an edit offers only those it can become. */
export function groupTypes(
  group: "cash" | "investments",
  editing: boolean,
): Type[] {
  if (group === "cash")
    return editing
      ? ["deposit", "withdrawal", "income", "fee"]
      : ["deposit", "withdrawal", "income", "fee", "transfer", "exchange"];
  return editing ? ["buy", "sell"] : ["buy", "sell", "units"];
}

/** The group of a type or a plugin's entry (whose key starts with entry:). */
export function groupOf(type: string): Group {
  if (type.startsWith("entry:")) return "plugins";
  return type === "buy" || type === "sell" || type === "units"
    ? "investments"
    : "cash";
}

/** The groups offered when editing or not, with the plugins last only for a create that has entries. */
export function groupsOffered(editing: boolean, entryCount: number): Group[] {
  const groups: Group[] = ["cash", "investments"];
  if (!editing && entryCount > 0) groups.push("plugins");
  return groups;
}

/** The plugins' distinct names, in first-seen order, joined by a comma. */
export function pluginNames(plugins: string[]): string {
  return [...new Set(plugins)].join(", ");
}
