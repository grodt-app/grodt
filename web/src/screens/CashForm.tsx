import {
  AmountField,
  decimalPattern,
  decimalText,
  GroupRow,
  HiddenField,
  SelectField,
  Stack,
  Text,
} from "@grodt/piggybank";
import type { Dispatch, SetStateAction } from "react";
import type { Account, Brokerage, Portfolio, Transaction } from "../api.gen";
import { currencies } from "../api.gen";
import { t } from "../messages";
import { formatMoney } from "../money";
import { accountOptions } from "../placeOptions";
import { type ExchangeDraft, readExchangeAmount } from "./exchange";
import {
  Details,
  ExchangeRateLine,
  Sides,
  type SidesState,
} from "./FormDetails";
import type { TradeState } from "./tradeState";
import type { Type } from "./transactionTypes";

/**
 * The amount as the page's headline: a large input over a rule, the currency as a pill under it, and the errors of
 * either below.
 */
export function AmountHero({
  name = "amount",
  currencyName = "currency",
  label = t("field.amount"),
  defaultValue,
  value,
  onChange,
  currency,
  currencyValue,
  onCurrencyChange,
  amountError,
  currencyError,
  currencyMessage,
  locale,
}: {
  name?: string;
  currencyName?: string;
  label?: string;
  defaultValue?: string;
  value?: string;
  onChange?: (value: string) => void;
  currency: string;
  currencyValue?: string;
  onCurrencyChange?: (value: string) => void;
  amountError?: string;
  currencyError?: string;
  currencyMessage?: string;
  locale: string;
}) {
  const controlledCurrency =
    currencyValue !== undefined && onCurrencyChange !== undefined;
  const currencyField = (
    <SelectField
      name={currencyName}
      label={t("field.currency")}
      options={Object.keys(currencies).map((c): [string, string] => [c, c])}
      defaultValue={controlledCurrency ? undefined : currency}
      value={controlledCurrency ? currencyValue : undefined}
      onChange={controlledCurrency ? onCurrencyChange : undefined}
      error={currencyError}
      variant="pill"
    />
  );
  return (
    <AmountField
      name={name}
      label={label}
      defaultValue={defaultValue}
      value={value}
      onChange={onChange}
      required
      error={amountError}
      locale={locale}
      formatMessage={(example) => t("field.amount.format", { example })}
      currency={
        currencyMessage ? (
          <Stack align="center" gap="snug">
            {currencyField}
            <Text variant="label" tone="danger">
              {currencyMessage}
            </Text>
          </Stack>
        ) : (
          currencyField
        )
      }
    />
  );
}

/** What the exchange form holds and how it changes, passed from the form above it. */
export type ExchangeForm = {
  draft: ExchangeDraft;
  onChange: (patch: Partial<ExchangeDraft>) => void;
  available?: string;
  sameCurrency: boolean;
  editing: boolean;
};

/** A cash type's form: its amount, then its details, and for a transfer its two sides. */
export function CashForm({
  type,
  transaction: tx,
  account,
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
  exchange,
}: {
  type: Type;
  transaction?: Transaction;
  account: Account;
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
  exchange?: ExchangeForm;
}) {
  if (type === "exchange" && exchange) {
    const { draft } = exchange;
    return (
      <>
        <AmountHero
          label={t("exchange.paid")}
          value={draft.paid}
          onChange={(value) => exchange.onChange({ paid: value })}
          currency={draft.paidCurrency}
          currencyValue={draft.paidCurrency}
          onCurrencyChange={(value) =>
            exchange.onChange({ paidCurrency: value })
          }
          amountError={errors("amount.amount")}
          currencyError={errors("amount.currency")}
          locale={locale}
        />
        <Stack gap="section">
          {exchange.available && (
            <Stack align="center">
              <Text variant="label" tone="muted">
                {t("field.trade.cash.available", {
                  amount: formatMoney(
                    {
                      amount: exchange.available,
                      currency: draft.paidCurrency,
                    },
                    locale,
                  ),
                })}
              </Text>
            </Stack>
          )}
          <AmountHero
            name="got"
            currencyName="gotCurrency"
            label={t("exchange.got")}
            value={draft.got}
            onChange={(value) => exchange.onChange({ got: value })}
            currency={draft.gotCurrency}
            currencyValue={draft.gotCurrency}
            onCurrencyChange={(value) =>
              exchange.onChange({ gotCurrency: value })
            }
            amountError={errors("got.amount")}
            currencyError={
              exchange.sameCurrency ? undefined : errors("got.currency")
            }
            currencyMessage={
              exchange.sameCurrency ? t("exchange.sameCurrency") : undefined
            }
            locale={locale}
          />
        </Stack>
        <ExchangeRateLine
          paid={readExchangeAmount(draft.paid, locale)}
          paidCurrency={draft.paidCurrency}
          received={readExchangeAmount(draft.got, locale)}
          receivedCurrency={draft.gotCurrency}
          locale={locale}
        />
        <Details
          trade={trade}
          setTrade={setTrade}
          today={today}
          locale={locale}
          accounts={accounts}
          brokerages={brokerages}
          portfolios={exchange.editing ? [] : portfolios}
          errors={errors}
          place={{
            value: {
              accountId: draft.fromAccountId,
              portfolioId: trade.place.portfolioId,
            },
            onChange: (place) => {
              exchange.onChange({ fromAccountId: place.accountId });
              setTrade((prev) =>
                prev.place.accountId === place.accountId &&
                prev.place.portfolioId === place.portfolioId
                  ? prev
                  : { ...prev, place },
              );
            },
          }}
        >
          <GroupRow
            label={t("exchange.toAccount")}
            select={{
              name: "toAccountId",
              value: draft.toAccountId,
              options: accountOptions(accounts, brokerages),
              onChange: (value) => exchange.onChange({ toAccountId: value }),
            }}
            error={errors("toAccountId")}
          />
          {!exchange.editing && (
            <GroupRow
              label={t("exchange.fee")}
              error={errors("fee")}
              input={{
                name: "fee",
                value: draft.fee,
                onChange: (value) => exchange.onChange({ fee: value }),
                placeholder: "0",
                unit: t("exchange.feeIn", { currency: draft.paidCurrency }),
                inputMode: "decimal",
                pattern: decimalPattern(locale, 8),
                formatMessage: t("field.amount.format", {
                  example: decimalText("12.50", locale),
                }),
              }}
            />
          )}
        </Details>
      </>
    );
  }
  const income = type === "income";
  const transfer = type === "transfer";
  return (
    <>
      <AmountHero
        defaultValue={decimalText(tx?.amount.amount ?? "", locale)}
        currency={tx?.amount.currency ?? account.currency}
        amountError={errors("amount.amount")}
        currencyError={errors("amount.currency")}
        locale={locale}
      />
      {transfer ? (
        <>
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
      ) : (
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
          {income && (
            <>
              <GroupRow
                label={t("field.trade.cash.sell")}
                toggle={{
                  checked: trade.cashOn,
                  onChange: (checked) =>
                    setTrade((prev) => ({ ...prev, cashOn: checked })),
                }}
                error={errors("settlement")}
              />
              <HiddenField
                name="settlement"
                value={trade.cashOn ? "cash" : "external"}
              />
            </>
          )}
        </Details>
      )}
    </>
  );
}
