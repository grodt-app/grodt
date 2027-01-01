import type { Instrument } from "../api.gen";

/** Whether the user holds units of i. */
export const held = (i: Instrument) => !!i.held && /[1-9]/.test(i.held);

/** The rank of i in a list: what is held first, then what was used, then what never was. */
const rank = (i: Instrument) => (held(i) ? 0 : i.lastUsed ? 1 : 2);

/** By rank, then the newest use first, then by symbol. */
const byUse = (a: Instrument, b: Instrument) =>
  rank(a) - rank(b) ||
  (b.lastUsed ?? "").localeCompare(a.lastUsed ?? "") ||
  a.symbol.localeCompare(b.symbol);

/** Whether i's symbol or name contains q, which is trimmed and lowercased. */
const matches = (i: Instrument, q: string) =>
  i.symbol.toLowerCase().includes(q) || i.name.toLowerCase().includes(q);

/**
 * The picker's lists: the user's instruments that are not hidden, and the hidden ones, all but in edit mode only
 * those a query matches.
 */
export function pickerSections(
  instruments: Instrument[],
  heldByAccount: Record<string, string> | undefined,
  query: string,
  edit: boolean,
): { yours: Instrument[]; hidden: Instrument[] } {
  // The quantity of i an account holds, when there is one.
  const quantityOf = (i: Instrument) => heldByAccount?.[i.id];
  const q = query.trim();
  const lower = q.toLowerCase();
  const yours = [...instruments]
    .filter((i) => !i.hidden && (!q || matches(i, lower)))
    .sort(
      (a, b) =>
        Number(quantityOf(b) !== undefined) -
          Number(quantityOf(a) !== undefined) || byUse(a, b),
    );
  const hiddenAll = instruments.filter((i) => i.hidden);
  const hidden = edit
    ? hiddenAll
    : hiddenAll.filter((i) => q && matches(i, lower));
  return { yours, hidden };
}
