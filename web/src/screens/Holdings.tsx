import {
  Inline,
  List,
  Menu,
  type MenuItem,
  PageHeader,
  SearchField,
  Section,
  SegmentedControl,
  Stack,
  Text,
} from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { isNotFound } from "../api";
import type { HoldingListScreen } from "../api.gen";
import { type MessageKey, t } from "../messages";
import {
  accountsQuery,
  brokeragesQuery,
  portfoliosQuery,
  screenQuery,
} from "../queries";
import { navigate, useSearch } from "../router";
import { scopeTrail } from "../trails";
import { scopeOf } from "./Holding";
import {
  type HoldingSort,
  inClass,
  matches,
  nextSort,
  orderHoldings,
  type SortKey,
  sortOf,
  sortParams,
} from "./holdingsView";
import { NotFound } from "./NotFound";
import { holdingItem, listState } from "./Sections";

// The server's scope order, which decides the screen Back opens when the address names more than one.
const backOrder = ["accountId", "portfolioId", "brokerageId"];
const sortLabels: Record<SortKey, MessageKey> = {
  value: "holdings.sort.value",
  gain: "holdings.sort.gain",
  name: "holdings.sort.name",
};

/** The words of a sort's order: high to low or low to high for a figure, A to Z or Z to A for a name. */
const orderWords = (sort: HoldingSort) =>
  sort.key === "name"
    ? t(sort.descending ? "holdings.order.za" : "holdings.order.az")
    : t(sort.descending ? "holdings.order.high" : "holdings.order.low");

/**
 * Every holding of a scope (an account, a brokerage or a portfolio), from the address's scope filters as the
 * Transactions screen reads them, or of everything the user holds; each opens its Holding screen in the scope. A search
 * field finds one by name or symbol and the asset-class pills narrow the list, both kept in the address but for the
 * search, which is the screen's own.
 */
export function HoldingsScreen() {
  const address = useSearch();
  const search = new URLSearchParams(address);
  const scope = scopeOf(address);
  const [query, setQuery] = useState("");
  const holdings = useQuery(
    screenQuery<HoldingListScreen>("holdings", Object.fromEntries(scope)),
  );
  const accounts = useQuery({
    ...accountsQuery,
    enabled: scope.has("accountId"),
  });
  const brokerages = useQuery({
    ...brokeragesQuery,
    enabled: scope.has("accountId") || scope.has("brokerageId"),
  });
  const portfolios = useQuery({
    ...portfoliosQuery,
    enabled: scope.has("portfolioId"),
  });
  const lists = {
    accounts: accounts.data?.items,
    brokerages: brokerages.data?.items,
    portfolios: portfolios.data?.items,
  };
  if (isNotFound(holdings.error)) return <NotFound />;
  const data = holdings.data;
  const scoped = backOrder.find((name) => search.has(name));
  const sort = sortOf(search);
  const classes = data?.assetClasses ?? [];
  const chosen =
    classes.find((entry) => entry.class === search.get("class"))?.class ??
    "all";
  // A change to the class or the sort is a new address, the scope kept, in place of this one.
  const keep = (change: (next: URLSearchParams) => void) => {
    const next = new URLSearchParams(search);
    change(next);
    navigate(`/holdings${next.size ? `?${next}` : ""}`, true);
  };
  const chooseClass = (value: string) =>
    keep((next) => {
      if (value === "all") next.delete("class");
      else next.set("class", value);
    });
  const chooseSort = (key: SortKey) =>
    keep((next) => sortParams(next, nextSort(sort, key)));
  const clear = () => {
    setQuery("");
    keep((next) => next.delete("class"));
  };
  const held = data && chosen !== "all" ? inClass(data, chosen) : undefined;
  const shown = data
    ? orderHoldings(data, sort).filter(
        (row) =>
          (held === undefined || held.has(row.id)) && matches(row, query),
      )
    : undefined;
  const typed = query.trim();
  const noneShown =
    data !== undefined && data.holdings.length > 0 && shown?.length === 0;
  const emptyLine = noneShown
    ? typed
      ? t("holdings.none", { query: typed })
      : t("holdings.noneInClass")
    : t("holdings.empty");
  const menu: MenuItem[] = (["value", "gain", "name"] as SortKey[]).map(
    (key) => ({
      label: t(sortLabels[key]),
      onSelect: () => chooseSort(key),
      checked: key === sort.key,
      end:
        key === sort.key
          ? {
              icon: sort.descending ? "arrow-down" : "arrow-up",
              label: orderWords(sort),
            }
          : undefined,
    }),
  );
  return (
    <>
      <PageHeader
        title={t("nav.holdings")}
        trail={scoped ? scopeTrail(scope, lists) : undefined}
        line={scoped ? (data?.scopeName ?? undefined) : undefined}
      />
      {data && data.holdings.length >= 2 && (
        <Stack gap="md">
          <SearchField
            label={t("holdings.search")}
            value={query}
            onChange={setQuery}
            placeholder={t("holdings.searchHint")}
          />
          <Inline
            align="center"
            gap="sm"
            justify={classes.length >= 2 ? "between" : "end"}
          >
            {classes.length >= 2 && (
              <SegmentedControl
                legend={t("holdings.class")}
                name="class"
                value={chosen}
                options={[
                  ["all", t("holdings.class.all")],
                  ...classes.map((entry): [string, string] => [
                    entry.class,
                    t(`holdings.class.${entry.class}` as MessageKey),
                  ]),
                ]}
                onChange={chooseClass}
              />
            )}
            <Menu
              icon="sort"
              label={t("holdings.sort", {
                key: t(sortLabels[sort.key]),
                order: orderWords(sort),
              })}
              title={t("holdings.sortBy")}
              items={menu}
            />
          </Inline>
        </Stack>
      )}
      <Section
        label={t("holdings.title")}
        state={noneShown ? "empty" : listState(holdings, shown)}
        errorLine={t("section.error")}
        onRetry={() => holdings.refetch()}
        emptyLine={emptyLine}
        onAdd={noneShown ? clear : undefined}
        emptyAddLabel={noneShown ? t("holdings.clear") : undefined}
      >
        {shown && (
          <>
            <List
              items={shown.map((row) => holdingItem(row, scope.toString()))}
            />
            {data?.incomplete && (
              <Text variant="label" tone="muted">
                {data.incomplete}
              </Text>
            )}
          </>
        )}
      </Section>
    </>
  );
}
