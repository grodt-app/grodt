import type { IconName } from "@grodt/piggybank";
import { t } from "../messages";

/** The transaction types the form records as one row (only the keys are used). */
const types = {
  deposit: true,
  withdrawal: false,
  fee: false,
  income: true,
  buy: false,
  sell: true,
};
/**
 * A transfer of cash, a transfer of units and an exchange are types of the form too: a transfer records two rows, an
 * exchange a transfer in two currencies.
 */
export type Type = keyof typeof types | "transfer" | "units" | "exchange";
/** Every type the app names (only the keys are used); a transfer's two rows come from the form's transfers. */
const directions = { ...types, transferIn: true, transferOut: false };
type Named = keyof typeof directions | "transfer" | "units" | "exchange";
export const typeName = (type: string) =>
  type in directions ||
  type === "transfer" ||
  type === "units" ||
  type === "exchange"
    ? t(`transaction.type.${type as Named}`)
    : type;

// The icon of each type's tile; a transfer's two rows share the one its cash move does, and so does an exchange.
export const typeIconNames: Partial<Record<string, IconName>> = {
  deposit: "deposit",
  withdrawal: "withdrawal",
  income: "income",
  fee: "fee",
  buy: "buy",
  sell: "sell",
  transferIn: "transfer",
  transferOut: "transfer",
  exchange: "transfer",
};
