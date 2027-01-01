import {
  Button,
  List,
  Notice,
  PageHeader,
  Section,
  SegmentedControl,
} from "@grodt/piggybank";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import type {
  TransactionsScreen as Screen,
  TransactionMonth,
} from "../api.gen";
import { type MessageKey, t } from "../messages";
import {
  accountsQuery,
  brokeragesQuery,
  instrumentQuery,
  portfoliosQuery,
} from "../queries";
import { navigate, useSearch } from "../router";
import { underScope } from "../trails";
import { listState, screenTransactionRow } from "./Sections";
import { TransactionSheet } from "./TransactionForm";

/** The type chips, each with the transaction types it picks; All picks every type. */
const typeChips: Record<string, string[]> = {
  all: [],
  deposits: ["deposit"],
  withdrawals: ["withdrawal"],
  income: ["income"],
  fees: ["fee"],
  transfers: ["transferIn", "transferOut"],
};
const periods = ["all", "year", "12m"] as const;
const scopeFilters = [
  "accountId",
  "brokerageId",
  "portfolioId",
  "instrumentId",
];

/**
 * Every transaction of a scope, at /transactions, by the scope filters of its address (and an instrument, from a
 * Holding screen), with type and period chips
 * whose choice is kept in the address too. One card per month, newest first; the next page loads as the user nears
 * the end, or with "Load more". It reads its screen endpoint; adding reads the form's pickers.
 */
export function TransactionsScreen() {
  const search = new URLSearchParams(useSearch());
  const type = search.get("type") ?? "all";
  const types = typeChips[type] ?? [];
  const period = periods.find((p) => p === search.get("period")) ?? "all";
  const scope = new URLSearchParams();
  for (const name of scopeFilters)
    if (search.has(name)) scope.set(name, search.get(name) ?? "");
  const query = new URLSearchParams(scope);
  for (const typ of types) query.append("type", typ);
  if (period !== "all") query.set("period", period);
  const list = useInfiniteQuery({
    queryKey: ["screens", "transactions", query.toString()],
    queryFn: ({ pageParam }) => {
      const page = new URLSearchParams(query);
      if (pageParam) page.set("cursor", pageParam);
      return api<Screen>("GET", `/api/v1/screens/transactions?${page}`);
    },
    initialPageParam: "",
    getNextPageParam: (last) => last.nextCursor,
  });
  const { hasNextPage, isFetching, isFetchNextPageError, fetchNextPage } = list;
  // The "Load more" button loads the next page by itself once it is near the screen.
  const more = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const button = more.current;
    if (!button || !hasNextPage || isFetching || isFetchNextPageError) return;
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) fetchNextPage();
      },
      { rootMargin: "600px" },
    );
    observer.observe(button);
    return () => observer.disconnect();
  }, [hasNextPage, isFetching, isFetchNextPageError, fetchNextPage]);

  const choose = (name: string, value: string) => {
    if (value === "all") search.delete(name);
    else search.set(name, value);
    navigate(`/transactions${search.size ? `?${search}` : ""}`, true);
  };
  const clearChips = () => {
    search.delete("type");
    search.delete("period");
    navigate(`/transactions${search.size ? `?${search}` : ""}`, true);
  };

  // Adding a transaction picks the account of the scope, or the first of the brokerage, or the first of all.
  const accounts = useQuery(accountsQuery);
  const brokerages = useQuery({
    ...brokeragesQuery,
    enabled: scope.has("accountId") || scope.has("brokerageId"),
  });
  const portfolios = useQuery({
    ...portfoliosQuery,
    enabled: scope.has("portfolioId"),
  });
  const instrumentId = scope.get("instrumentId");
  const instrument = useQuery({
    ...instrumentQuery(instrumentId ?? ""),
    enabled: instrumentId !== null,
  });
  const lists = {
    accounts: accounts.data?.items,
    brokerages: brokerages.data?.items,
    portfolios: portfolios.data?.items,
  };
  const [adding, setAdding] = useState(false);
  const account = accounts.data?.items.find((a) =>
    search.has("accountId")
      ? a.id === search.get("accountId")
      : !search.has("brokerageId") ||
        a.brokerageId === search.get("brokerageId"),
  );

  // A month that goes on in the next page is one card.
  const months: TransactionMonth[] = [];
  for (const m of list.data?.pages.flatMap((p) => p.months) ?? []) {
    const last = months.at(-1);
    if (last?.title === m.title)
      months[months.length - 1] = { ...last, rows: [...last.rows, ...m.rows] };
    else months.push(m);
  }
  const items = list.data && months.flatMap((m) => m.rows);
  // An instrument's transactions go back to its Holding screen, in the rest of the scope.
  scope.delete("instrumentId");
  const trail = instrumentId
    ? instrument.data
      ? [
          ...underScope(scope, lists),
          {
            label: instrument.data.name,
            to: `/holdings/${instrumentId}?${scope}`,
          },
        ]
      : underScope(scope, lists)
    : underScope(search, lists);
  const chips = (
    keys: readonly string[],
    prefix: "transactions.type" | "transactions.period",
  ) =>
    keys.map((k): [string, string] => [k, t(`${prefix}.${k}` as MessageKey)]);
  return (
    <>
      <PageHeader
        trail={trail}
        title={t("transactions.title")}
        menu={
          account
            ? [{ label: t("transaction.add"), onSelect: () => setAdding(true) }]
            : []
        }
      />
      <SegmentedControl
        legend={t("transactions.type")}
        name="type"
        value={type in typeChips ? type : "all"}
        options={chips(Object.keys(typeChips), "transactions.type")}
        onChange={(v) => choose("type", v)}
      />
      <SegmentedControl
        legend={t("transactions.period")}
        name="period"
        value={period}
        options={chips(periods, "transactions.period")}
        onChange={(v) => choose("period", v)}
      />
      {items && items.length === 0 && (type !== "all" || period !== "all") ? (
        <Section
          title={t("transactions.title")}
          state="empty"
          emptyLine={t("transactions.none")}
          onAdd={clearChips}
          emptyAddLabel={t("transactions.clear")}
        />
      ) : months.length === 0 ? (
        <Section
          title={t("transactions.title")}
          state={listState(list, items)}
          errorLine={t("section.error")}
          onRetry={() => list.refetch()}
          emptyLine={t("transactions.empty")}
          onAdd={account ? () => setAdding(true) : undefined}
          emptyAddLabel={t("section.add")}
        />
      ) : (
        months.map((m) => (
          <Section key={m.title} title={m.title} state="ready">
            <List items={m.rows.map(screenTransactionRow)} />
          </Section>
        ))
      )}
      {hasNextPage && (
        <Button
          ref={more}
          variant="secondary"
          wide
          disabled={list.isFetchingNextPage}
          onPress={() => fetchNextPage()}
        >
          {list.isFetchingNextPage
            ? t("transactions.loadingMore")
            : t("transactions.loadMore")}
        </Button>
      )}
      {isFetchNextPageError && (
        <Notice tone="error">{t("section.error")}</Notice>
      )}
      {account && (
        <TransactionSheet
          open={adding}
          onClose={() => setAdding(false)}
          account={account}
          portfolioId={search.get("portfolioId") ?? undefined}
        />
      )}
    </>
  );
}
