import {
  AmountField,
  decimalPattern,
  decimalText,
  Group,
  GroupRow,
} from "@grodt/piggybank";
import type { Dispatch, SetStateAction } from "react";
import type {
  Account,
  Brokerage,
  Instrument,
  Portfolio,
  Transaction,
} from "../api.gen";
import { currencies } from "../api.gen";
import { type MessageKey, t } from "../messages";
import { readDecimal, tradeAmount } from "../money";
import {
  Details,
  figure,
  InstrumentLine,
  Sides,
  type SidesState,
} from "./FormDetails";
import type { TradeState } from "./tradeState";

/** A transfer of units' form: its quantity, unit price and worth, then its date and two sides. */
export function UnitsForm({
  transaction: tx,
  chosen,
  accounts,
  brokerages,
  portfolios,
  today,
  locale,
  trade,
  setTrade,
  sides,
  setSides,
  own,
  errors,
  errorOnAccount,
  held,
  priceHint,
  valued,
}: {
  transaction?: Transaction;
  chosen: Instrument | undefined;
  accounts: Account[];
  brokerages: Brokerage[];
  portfolios: Portfolio[];
  today: string;
  locale: string;
  trade: TradeState;
  setTrade: Dispatch<SetStateAction<TradeState>>;
  sides: SidesState;
  setSides: Dispatch<SetStateAction<SidesState>>;
  own: "from" | "to";
  errors: (name: string) => string | undefined;
  errorOnAccount?: "from" | "to";
  held: Record<string, string>;
  priceHint: MessageKey | undefined;
  valued: { currency: string; stored: string } | undefined;
}) {
  const currency = chosen?.currency ?? valued?.currency ?? "";
  const minor = currencies[currency] ?? 2;
  const amountMessage = t("field.amount.format", {
    example: decimalText("12.50", locale),
  });
  const pattern = decimalPattern(locale, 8);
  const read = (typed: string) =>
    typed.trim() === "" ? "" : (readDecimal(typed, locale) ?? "");
  const worth = valued
    ? null
    : tradeAmount(false, read(trade.quantity), read(trade.price), "", minor);
  return (
    <>
      {!tx && (
        <InstrumentLine
          chosen={chosen}
          held={held}
          locale={locale}
          error={errors("instrumentId")}
        />
      )}
      <AmountField
        name="quantity"
        label={t("field.quantity")}
        value={trade.quantity}
        onChange={(value) => setTrade((prev) => ({ ...prev, quantity: value }))}
        required
        error={errors("quantity")}
        locale={locale}
        formatMessage={(example) => t("field.amount.format", { example })}
        currency={null}
      />
      <Group note={priceHint ? t(priceHint) : undefined}>
        <GroupRow
          label={t("field.price")}
          input={{
            name: "price",
            value: trade.price,
            onChange: (value) =>
              setTrade((prev) => ({ ...prev, price: value })),
            placeholder: "0",
            unit: currency,
            inputMode: "decimal",
            pattern,
            required: true,
            formatMessage: amountMessage,
          }}
          error={errors("price")}
        />
        {valued ? (
          <GroupRow
            label={t("field.amount.worth")}
            input={{
              name: "amount",
              value: trade.amount,
              onChange: (value) =>
                setTrade((prev) => ({ ...prev, amount: value })),
              placeholder: "0",
              unit: currency,
              inputMode: "decimal",
              pattern,
              required: true,
              formatMessage: amountMessage,
            }}
            error={
              errors("amount") ??
              errors("amount.amount") ??
              errors("amount.currency")
            }
          />
        ) : (
          <GroupRow
            label={t("field.amount.worth")}
            value={figure(worth, currency, locale)}
          />
        )}
      </Group>
      <Details
        trade={trade}
        setTrade={setTrade}
        today={today}
        locale={locale}
        accounts={accounts}
        brokerages={brokerages}
        portfolios={portfolios}
        errors={errors}
      />
      <Sides
        transaction={tx}
        own={own}
        sides={sides}
        setSides={setSides}
        accounts={accounts}
        brokerages={brokerages}
        portfolios={portfolios}
        errorOnAccount={errorOnAccount}
      />
    </>
  );
}
