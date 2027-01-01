import { type MessageKey, t } from "./messages";

/**
 * The line of the delete sheet of an account or a portfolio named name with count transactions.
 */
export function deleteLine(
  kind: "account" | "portfolio",
  name: string,
  count: number,
): string {
  if (count === 0) return t(`${kind}.delete.line` as MessageKey, { name });
  if (count === 1)
    return t(`${kind}.delete.transactions.one` as MessageKey, { name });
  return t(`${kind}.delete.transactions` as MessageKey, {
    name,
    count: String(count),
  });
}
