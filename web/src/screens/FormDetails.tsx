import {
  DateField,
  decimalText,
  FieldGroup,
  Group,
  GroupRow,
  Stack,
  Text,
} from "@grodt/piggybank";
import type { Dispatch, ReactNode, SetStateAction } from "react";
import type {
  Account,
  Brokerage,
  Instrument,
  Portfolio,
  Transaction,
} from "../api.gen";
import { t } from "../messages";
import { formatQuantity } from "../money";
import { accountOptions, portfolioOptions } from "../placeOptions";
import { exchangeRateLine } from "./exchange";
import type { TradeState } from "./tradeState";

/** One place of a transaction or a side of a transfer: its account and portfolio ("" for none). */
export type Place = { accountId: string; portfolioId: string };

/** Both sides of a transfer, as chosen on the form. */
export type SidesState = { from: Place; to: Place };

/**
 * The details group every form shares: Date, then Portfolio (when the user has portfolios), then Account, in that
 * order, with any rows after them given as children (a switch and a hidden field). Without place, it is the Date group
 * alone, as a transfer's.
 */
export function Details({
  trade,
  setTrade,
  today,
  locale,
  accounts,
  brokerages,
  portfolios,
  place,
  errors,
  children,
}: {
  trade: TradeState;
  setTrade: Dispatch<SetStateAction<TradeState>>;
  today: string;
  locale: string;
  accounts: Account[];
  brokerages: Brokerage[];
  portfolios: Portfolio[];
  place?: { value: Place; onChange: (value: Place) => void };
  errors: (name: string) => string | undefined;
  children?: ReactNode;
}) {
  const portfolioChoices = portfolioOptions(portfolios);
  const accountChoices = accountOptions(accounts, brokerages);
  const onDate = (day: string) =>
    setTrade((prev) => (prev.date === day ? prev : { ...prev, date: day }));
  return (
    <Group>
      <DateField
        name="date"
        label={t("field.date")}
        defaultValue={trade.date || today}
        today={today}
        max={today}
        locale={locale}
        error={errors("date")}
        onChange={onDate}
        previousMonthLabel={t("date.previousMonth")}
        nextMonthLabel={t("date.nextMonth")}
        todayLabel={t("date.today")}
        yesterdayLabel={t("date.yesterday")}
      />
      {place && portfolios.length > 0 && (
        <GroupRow
          label={t("field.portfolio")}
          select={{
            name: "portfolioId",
            value: place.value.portfolioId,
            options: portfolioChoices,
            onChange: (value) =>
              place.onChange({ ...place.value, portfolioId: value }),
          }}
          error={errors("portfolioId")}
        />
      )}
      {place && (
        <GroupRow
          label={t("field.account")}
          select={{
            name: "accountId",
            value: place.value.accountId,
            options: accountChoices,
            onChange: (value) =>
              place.onChange({ ...place.value, accountId: value }),
          }}
          error={errors("accountId")}
        />
      )}
      {children}
    </Group>
  );
}

/**
 * Both sides of a transfer, each its own group of Portfolio (when the user has portfolios) then Account. An edit
 * fixes the other side, with its note; the refusal of the same place is shown at the Account row of the side it
 * names, errorOnAccount.
 */
export function Sides({
  transaction: tx,
  own,
  sides,
  setSides,
  accounts,
  brokerages,
  portfolios,
  errorOnAccount,
}: {
  transaction?: Transaction;
  own: "from" | "to";
  sides: SidesState;
  setSides: Dispatch<SetStateAction<SidesState>>;
  accounts: Account[];
  brokerages: Brokerage[];
  portfolios: Portfolio[];
  errorOnAccount?: "from" | "to";
}) {
  const accountChoices = accountOptions(accounts, brokerages);
  const portfolioChoices = portfolioOptions(portfolios);
  const side = (name: "from" | "to") => {
    // An edit changes only its own side; the other row's is shown, fixed.
    const fixed = !!tx && name !== own;
    const at = sides[name];
    return (
      <FieldGroup
        title={t(name === "from" ? "field.from" : "field.to")}
        note={fixed ? t("transfer.otherSide") : undefined}
      >
        <Group>
          {portfolios.length > 0 && (
            <GroupRow
              label={t("field.portfolio")}
              select={{
                name: `${name}.portfolioId`,
                value: at.portfolioId,
                options: portfolioChoices,
                onChange: (value) =>
                  setSides((s) => ({
                    ...s,
                    [name]: { ...s[name], portfolioId: value },
                  })),
                disabled: fixed,
              }}
            />
          )}
          <GroupRow
            label={t("field.account")}
            select={{
              name: `${name}.accountId`,
              value: at.accountId,
              options: accountChoices,
              onChange: (value) =>
                setSides((s) => ({
                  ...s,
                  [name]: { ...s[name], accountId: value },
                })),
              disabled: fixed,
            }}
            error={
              errorOnAccount === name ? t("transfer.sameSides") : undefined
            }
          />
        </Group>
      </FieldGroup>
    );
  };
  return (
    <>
      {side("from")}
      {side("to")}
    </>
  );
}

/** A worked-out figure with its currency code: zero when there is none. */
export const figure = (
  value: string | null,
  currency: string,
  locale: string,
) => `${decimalText(value ?? "0", locale)}${currency ? ` ${currency}` : ""}`;

/** The muted line under an exchange's amounts: "1 EUR = 399.52 HUF" when both are above zero. */
export function ExchangeRateLine({
  paid,
  paidCurrency,
  received,
  receivedCurrency,
  locale,
}: {
  paid: string;
  paidCurrency: string;
  received: string;
  receivedCurrency: string;
  locale: string;
}) {
  const line = exchangeRateLine(
    paid,
    paidCurrency,
    received,
    receivedCurrency,
    locale,
  );
  if (!line) return null;
  return (
    <Stack align="center">
      <Text variant="label" tone="muted">
        {line}
      </Text>
    </Stack>
  );
}

/**
 * The centred line above a trade's or a transfer of units' amount: the chosen instrument's name, or with held, "You
 * hold ..." for that account, then the refusal of the instrument field.
 */
export function InstrumentLine({
  chosen,
  held,
  locale,
  error,
}: {
  chosen: Instrument | undefined;
  held?: Record<string, string>;
  locale: string;
  error?: string;
}) {
  if (!chosen && !error) return null;
  return (
    <Stack align="center">
      {chosen && (
        <Text variant="label" tone="muted">
          {held
            ? t("field.trade.held", {
                quantity: formatQuantity(held[chosen.id] ?? "0", locale),
                name: chosen.name,
              })
            : chosen.exchange
              ? `${chosen.name} · ${chosen.exchange}`
              : chosen.name}
        </Text>
      )}
      {error && <Text tone="danger">{error}</Text>}
    </Stack>
  );
}
