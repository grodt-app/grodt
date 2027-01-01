import type { HoldingListScreen, HoldingRow } from "../api.gen";

/** The key a list of holdings is ordered by. */
export type SortKey = "value" | "gain" | "name";

/** How the Holdings screen orders its rows, and which way. */
export type HoldingSort = { key: SortKey; descending: boolean };

/** Whether the key's order goes high first by default: value and gain do, a name from A to Z does not. */
export const naturalDescending = (key: SortKey) => key !== "name";

/** The sort a chosen key gives: the same key flips the order, another key takes its natural one. */
export function nextSort(current: HoldingSort, key: SortKey): HoldingSort {
  return current.key === key
    ? { key, descending: !current.descending }
    : { key, descending: naturalDescending(key) };
}

/** The sort the address names, the default (value, high to low) when it names none or an unknown one. */
export function sortOf(search: URLSearchParams): HoldingSort {
  const param = search.get("sort");
  const key: SortKey = param === "gain" || param === "name" ? param : "value";
  const order = search.get("order");
  const descending =
    order === "asc" ? false : order === "desc" ? true : naturalDescending(key);
  return { key, descending };
}

/** Writes the sort into search, leaving out a key or an order that is the default. */
export function sortParams(search: URLSearchParams, sort: HoldingSort): void {
  if (sort.key === "value") search.delete("sort");
  else search.set("sort", sort.key);
  if (sort.descending === naturalDescending(sort.key)) search.delete("order");
  else search.set("order", sort.descending ? "desc" : "asc");
}

/** The text without its accents or case, so that a search ignores both. */
export function fold(text: string): string {
  return text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
}

/** Whether a holding's name or detail contains the query, ignoring case and accents. A blank query finds any. */
export function matches(row: HoldingRow, query: string): boolean {
  const wanted = fold(query.trim());
  return wanted === "" || fold(`${row.name} ${row.detail}`).includes(wanted);
}

/**
 * The screen's rows in the sort's order: a name as the rows come (the server orders them by name), a value or a gain
 * in its list's order (highest first), with every row that has none after them, last whichever the direction.
 */
export function orderHoldings(
  screen: HoldingListScreen,
  sort: HoldingSort,
): HoldingRow[] {
  if (sort.key === "name") {
    const rows = screen.holdings;
    return sort.descending ? [...rows].reverse() : rows;
  }
  const ids = sort.key === "value" ? screen.byValue : screen.byGain;
  const byId = new Map(screen.holdings.map((row) => [row.id, row]));
  const ranked = new Set(ids);
  const ordered = ids.flatMap((id) => {
    const row = byId.get(id);
    return row ? [row] : [];
  });
  const rest = screen.holdings.filter((row) => !ranked.has(row.id));
  return sort.descending
    ? [...ordered, ...rest]
    : [...ordered.reverse(), ...rest];
}

/** The ids of the rows of an asset class, or none when the screen holds nothing of it. */
export function inClass(
  screen: HoldingListScreen,
  assetClass: string,
): Set<string> {
  return new Set(
    screen.assetClasses.find((entry) => entry.class === assetClass)?.ids ?? [],
  );
}
