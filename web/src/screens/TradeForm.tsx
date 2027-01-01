import {
  AmountField,
  decimalPattern,
  decimalText,
  Group,
  GroupRow,
  HiddenField,
  SegmentedControl,
} from "@grodt/piggybank";
import { type Dispatch, type SetStateAction, useEffect } from "react";
import type {
  Account,
  Brokerage,
  Instrument,
  Portfolio,
  Transaction,
} from "../api.gen";
import { t } from "../messages";
import { formatMoney } from "../money";
import { Details, figure, InstrumentLine } from "./FormDetails";
import type { TradeFigures } from "./tradeFigures";
import type { TradeState } from "./tradeState";

/** The buy and sell form's fields, from the big number down to the cash switch. */
export function TradeForm({
  type,
  transaction: tx,
  chosen,
  accounts,
  brokerages,
  portfolios,
  today,
  locale,
  trade,
  setTrade,
  figures,
  feesTooHigh,
  errors,
  cashAvailable,
  cashLoading,
  held,
}: {
  type: "buy" | "sell";
  transaction?: Transaction;
  chosen: Instrument | undefined;
  accounts: Account[];
  brokerages: Brokerage[];
  portfolios: Portfolio[];
  today: string;
  locale: string;
  trade: TradeState;
  setTrade: Dispatch<SetStateAction<TradeState>>;
  figures: TradeFigures;
  feesTooHigh: boolean;
  errors: (name: string) => string | undefined;
  cashAvailable?: string;
  cashLoading: boolean;
  held: Record<string, string>;
}) {
  const sell = type === "sell";
  const currency = chosen?.currency ?? "";
  const valued = !!chosen?.valuedByPlugin;
  const mode = trade.mode;
  const formatMessage = (example: string) =>
    t("field.amount.format", { example });
  const amountMessage = formatMessage(decimalText("12.50", locale));
  const pattern = decimalPattern(locale, 8);

  const amountError = () =>
    errors("amount") ?? errors("amount.amount") ?? errors("amount.currency");
  const bigError = valued || mode === "total" ? amountError() : errors("price");
  const totalLabel = sell
    ? t("field.trade.totalReceived")
    : t("field.trade.totalPaid");
  const bigLabelText = valued
    ? sell
      ? t("field.amount.received")
      : t("field.amount.paid")
    : mode === "total"
      ? totalLabel
      : t("field.price");
  const bigLabel = currency ? `${bigLabelText} · ${currency}` : bigLabelText;

  const switchMode = (next: string) => {
    if (next !== "total" && next !== "unit") return;
    if (next === trade.mode) return;
    const value = next === "total" ? figures.total : figures.price;
    setTrade((prev) => ({
      ...prev,
      mode: next,
      big: value !== null ? decimalText(value, locale) : prev.big,
    }));
  };

  const storedCash = !!tx && tx.type === type && tx.settlement === "cash";
  const showRow =
    sell ||
    storedCash ||
    cashAvailable !== undefined ||
    (trade.cashOn && cashLoading);
  const hint =
    !sell && !storedCash && cashAvailable !== undefined
      ? t("field.trade.cash.available", {
          amount: formatMoney({ amount: cashAvailable, currency }, locale),
        })
      : undefined;
  useEffect(() => {
    if (!showRow && trade.cashOn)
      setTrade((prev) => (prev.cashOn ? { ...prev, cashOn: false } : prev));
  }, [showRow, trade.cashOn, setTrade]);

  return (
    <>
      {!tx && (
        <InstrumentLine
          chosen={chosen}
          held={sell ? held : undefined}
          locale={locale}
          error={errors("instrumentId")}
        />
      )}
      <AmountField
        name={valued ? "amount" : mode === "total" ? "total" : "price"}
        label={bigLabel}
        value={trade.big}
        onChange={(value) => setTrade((prev) => ({ ...prev, big: value }))}
        required
        error={bigError}
        locale={locale}
        formatMessage={formatMessage}
        currency={
          valued ? null : (
            <SegmentedControl
              legend={t("field.trade.mode.legend")}
              name="amountMode"
              value={mode}
              options={[
                ["total", t("field.trade.mode.total")],
                ["unit", t("field.trade.mode.unit")],
              ]}
              onChange={switchMode}
            />
          )
        }
      />
      {!valued && mode === "total" && (
        <HiddenField
          name="price"
          value={figures.price ?? (figures.quantityZero ? "0" : "")}
        />
      )}
      <HiddenField name="currency" value={currency} />
      <Group>
        <GroupRow
          label={t("field.quantity")}
          input={{
            name: "quantity",
            value: trade.quantity,
            onChange: (value) =>
              setTrade((prev) => ({ ...prev, quantity: value })),
            placeholder: "0",
            inputMode: "decimal",
            pattern,
            required: true,
            formatMessage: amountMessage,
          }}
          error={
            errors("quantity") ??
            (figures.quantityZero ? t("field.quantity.invalid") : undefined)
          }
        />
        {valued ? (
          <>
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
            <GroupRow
              label={t("field.fees")}
              input={{
                name: "fees",
                value: trade.fees,
                onChange: (value) =>
                  setTrade((prev) => ({ ...prev, fees: value })),
                placeholder: "0",
                unit: currency,
                inputMode: "decimal",
                pattern,
                formatMessage: amountMessage,
              }}
              error={feesTooHigh ? t("field.fees.tooHigh") : errors("fees")}
            />
          </>
        ) : (
          <>
            <GroupRow
              label={t("field.fees")}
              input={{
                name: "fees",
                value: trade.fees,
                onChange: (value) =>
                  setTrade((prev) => ({ ...prev, fees: value })),
                placeholder: "0",
                unit: currency,
                inputMode: "decimal",
                pattern,
                formatMessage: amountMessage,
              }}
              error={
                feesTooHigh
                  ? t(sell ? "field.fees.tooHigh.sell" : "field.fees.tooHigh")
                  : errors("fees")
              }
            />
            {mode === "total" ? (
              <GroupRow
                label={t("field.price")}
                value={figure(figures.price, currency, locale)}
                error={errors("price")}
              />
            ) : (
              <GroupRow
                label={totalLabel}
                value={figure(figures.total, currency, locale)}
                error={amountError()}
              />
            )}
          </>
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
        place={{
          value: trade.place,
          onChange: (place) => setTrade((prev) => ({ ...prev, place })),
        }}
      >
        {showRow && (
          <GroupRow
            label={
              sell ? t("field.trade.cash.sell") : t("field.trade.cash.buy")
            }
            hint={hint}
            toggle={{
              checked: trade.cashOn,
              onChange: (checked) =>
                setTrade((prev) => ({ ...prev, cashOn: checked })),
            }}
            error={errors("settlement")}
          />
        )}
        <HiddenField
          name="settlement"
          value={showRow && trade.cashOn ? "cash" : "external"}
        />
      </Details>
    </>
  );
}
