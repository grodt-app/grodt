import {
  Badge,
  Figure,
  List,
  type ListItem,
  Section,
  Stack,
  Text,
  Tile,
} from "@grodt/piggybank";
import type { ReactNode } from "react";
import type { CashRow, HoldingRow, TransactionRow } from "../api.gen";
import { currencyName } from "../currency";
import { t } from "../messages";
import { signedFigure } from "../signed";
import { typeIconNames, typeName } from "./transactionTypes";

/** The state of a section that lists items. */
export const listState = (
  query: { isError: boolean },
  items: unknown[] | undefined,
) =>
  query.isError
    ? "error"
    : !items
      ? "loading"
      : items.length === 0
        ? "empty"
        : "ready";

/** A transaction's row as the server wrote it, under a tile of its type's icon and its type's name ("Exchange" with
 * the transfer icon for an exchange); it opens its Transaction screen. */
export const screenTransactionRow = (r: TransactionRow): ListItem => ({
  id: r.id,
  to: `/transactions/${r.id}`,
  avatar: (
    <Tile icon={typeIconNames[r.exchange ? "exchange" : r.type] ?? "entry"} />
  ),
  title: typeName(r.exchange ? "exchange" : r.type),
  detail: r.detail,
  value: r.amount,
});

/** The part of a screen's query its sections use. */
type ScreenQuery = { isError: boolean; refetch: () => unknown };

/**
 * A screen's latest transactions (rows, from its query), and "See all", which opens the Transactions screen with the
 * scope filter (a query string such as "accountId=…"). Empty, it says emptyLine, with "Add" when onAdd is given; onAdd
 * is also "Add transaction" in its header.
 */
export function LatestSection({
  query,
  rows,
  filter,
  emptyLine,
  onAdd,
}: {
  query: ScreenQuery;
  rows: TransactionRow[] | undefined;
  filter: string;
  emptyLine: string;
  onAdd?: () => void;
}) {
  return (
    <Section
      title={t("account.transactions")}
      state={listState(query, rows)}
      errorLine={t("section.error")}
      onRetry={() => query.refetch()}
      emptyLine={emptyLine}
      onAdd={onAdd}
      addLabel={onAdd && t("transaction.add")}
      emptyAddLabel={onAdd && t("section.add")}
    >
      {rows && (
        <List
          items={rows.map(screenTransactionRow)}
          cap={5}
          seeAll={`/transactions?${filter}`}
        />
      )}
    </Section>
  );
}

/**
 * A screen's cash (rows, from its query), per account and currency, never summed across currencies: titled by its
 * account's name over the currency's. Nothing at all when it has no cash.
 */
export function CashSection({
  query,
  rows,
}: {
  query: ScreenQuery;
  rows: CashRow[] | undefined;
}) {
  if (!rows || rows.length === 0) return null;
  return (
    <Section
      title={t("account.cash")}
      state={listState(query, rows)}
      errorLine={t("section.error")}
      onRetry={() => query.refetch()}
    >
      <List
        items={rows.map((c) => ({
          id: `${c.accountId} ${c.currency}`,
          title: c.name,
          detail: currencyName(c.currency),
          value: c.value,
        }))}
      />
    </Section>
  );
}

/** A holding's row in a list: its name, its quantity and symbol, its value with its gain, and a Stale or Partial badge
 * where its figures are; it opens its Holding screen in the scope filter (a query string such as "accountId=…"). */
export const holdingItem = (row: HoldingRow, filter: string): ListItem => ({
  id: row.id,
  to: `/holdings/${row.id}?${filter}`,
  title: row.name,
  detail: row.detail,
  badge: row.checkSplit ? (
    <Badge>{t("split.check")}</Badge>
  ) : row.stale ? (
    <Badge stale>{t("holding.stale")}</Badge>
  ) : row.partial ? (
    <Badge>{t("home.partial")}</Badge>
  ) : undefined,
  value: (
    <Stack gap="hair" align="end">
      <Text variant="body-strong">{row.value}</Text>
      <Figure figure={signedFigure(row.gain)} size="small" />
    </Stack>
  ),
});

/**
 * A screen's holdings (rows, from its query), each with its name, its quantity, its value and gain, and a Stale badge
 * on an old price, then its cash as rows after them, then the line naming what their figures leave out. Each opens its
 * Holding screen in the scope filter (a query string such as "accountId=…"). With seeAll, more than 8 rows show their
 * first 8 and "See all" to the Holdings screen in the same scope, cash still after them.
 */
export function HoldingsSection({
  query,
  rows,
  cash,
  incomplete,
  filter,
  title = t("holdings.title"),
  seeAll = false,
  byCurrency = false,
  actions,
}: {
  query: ScreenQuery;
  rows: HoldingRow[] | undefined;
  cash?: CashRow[];
  incomplete: string | null | undefined;
  filter: string;
  title?: string;
  seeAll?: boolean;
  byCurrency?: boolean;
  actions?: ReactNode;
}) {
  const items = rows?.map((r) => holdingItem(r, filter));
  const cashItems: ListItem[] = (cash ?? []).map((c) => ({
    id: `cash ${c.accountId} ${c.currency}`,
    title: t("account.cash"),
    detail: byCurrency
      ? currencyName(c.currency)
      : `${c.name} · ${currencyName(c.currency)}`,
    value: c.value,
  }));
  return (
    <Section
      title={title}
      state={listState(query, rows && [...rows, ...(cash ?? [])])}
      errorLine={t("section.error")}
      onRetry={() => query.refetch()}
      emptyLine={t("holdings.empty")}
      actions={actions}
    >
      {items && (
        <>
          {seeAll && items.length > 8 ? (
            <List
              items={items}
              cap={8}
              seeAll={`/holdings?${filter}`}
              tail={cashItems}
            />
          ) : (
            <List items={items} tail={cashItems} />
          )}
          {incomplete && (
            <Text variant="label" tone="muted">
              {incomplete}
            </Text>
          )}
        </>
      )}
    </Section>
  );
}
