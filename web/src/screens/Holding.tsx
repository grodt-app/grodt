import {
  Badge,
  ChartPanel,
  Figure,
  List,
  type ListItem,
  PageHeader,
  Section,
} from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { isNotFound } from "../api";
import type { HoldingScreen as HoldingScreenData, LotRow } from "../api.gen";
import { explainChange } from "../explain";
import { type MessageKey, t } from "../messages";
import { PluginFrame } from "../PluginView";
import {
  accountsQuery,
  brokeragesQuery,
  portfoliosQuery,
  screenQuery,
} from "../queries";
import { ranges } from "../ranges";
import { useSearch } from "../router";
import { signedFigure } from "../signed";
import { scopeTrail } from "../trails";
import { InstrumentSheet } from "./Instrument";
import { NotFound } from "./NotFound";
import { LatestSection, listState } from "./Sections";
import { useSplits } from "./Splits";

/** The scope filters of a query string, in a fixed order: the scope a Holding screen was opened in. */
export const scopeOf = (search: string) => {
  const q = new URLSearchParams(search);
  const out = new URLSearchParams();
  for (const key of ["accountId", "portfolioId", "brokerageId"]) {
    const value = q.get(key);
    if (value) out.set(key, value);
  }
  return out;
};

/** A holding's lots, each with its date, its place, its quantity and price, and its cost. */
export function lotRows(lots: LotRow[]): ListItem[] {
  return lots.map((lot, i) => ({
    id: String(i),
    title: lot.opened,
    detail: lot.place || undefined,
    value: t("holding.lot", { quantity: lot.quantity, price: lot.price }),
    note: t("holding.lot.cost", { cost: lot.cost }),
  }));
}

/**
 * A holding in the scope of the address's query (an account, a portfolio, a brokerage, or everything): its value,
 * quantity, cost, average price, gain, realised gain, income and price with its date (Stale when old, Last trade when
 * no quote exists), its lots and its latest transactions, at /holdings/:id, from its one request. Above them
 * a chart: its price, or for a kind its plugin values, which has none, its value over the range, whose change is its
 * profit. Its menu renames the instrument for the user. The Holding panel of its kind, when a
 * plugin has one, is drawn in its frame under the figures, loaded by itself, so that a slow or broken plugin leaves the
 * rest of the screen alone.
 */
export function HoldingScreen({ id }: { id: string }) {
  const scope = scopeOf(useSearch());
  const [range, setRange] = useState("ALL");
  const screen = useQuery(
    screenQuery<HoldingScreenData>(`holding/${encodeURIComponent(id)}`, {
      ...Object.fromEntries(scope),
      range,
    }),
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
  const [renaming, setRenaming] = useState(false);
  const splits = useSplits({
    id,
    d: screen.data,
  });
  if (isNotFound(screen.error)) return <NotFound />;
  const d = screen.data;
  const lots = d ? lotRows(d.lots) : undefined;
  const f = d?.figures;
  // A plugin-valued kind's chart is the holding's value, with the change's parts; any other's is its price.
  const valueChart = d?.chart?.parts != null;
  const chartTitle = valueChart ? t("chart.holdingValue") : t("chart.price");
  const directionLabels = {
    up: t("figure.up"),
    down: t("figure.down"),
    flat: t("figure.flat"),
  };
  const items: ListItem[] = [];
  if (d) {
    items.push({
      id: "instrument",
      title: t("holding.instrument"),
      value: d.listing,
    });
    if (f)
      items.push(
        {
          id: "value",
          title: t("holding.value"),
          wrap: true,
          value: splits.checkBadge ? (
            <>
              {f.value} <Badge>{t("split.check")}</Badge>
            </>
          ) : (
            f.value
          ),
        },
        { id: "quantity", title: t("holding.quantity"), value: f.quantity },
        { id: "cost", title: t("holding.cost"), value: f.cost },
        { id: "avgPrice", title: t("holding.avgPrice"), value: f.avgPrice },
        {
          id: "gain",
          title: t("holding.gain"),
          value: (
            <Figure
              figure={signedFigure(f.gain)}
              directionLabels={directionLabels}
            />
          ),
        },
        {
          id: "realisedGain",
          title: t("holding.realisedGain"),
          value: (
            <Figure
              figure={signedFigure(f.realisedGain)}
              directionLabels={directionLabels}
            />
          ),
        },
        { id: "income", title: t("holding.income"), value: f.income },
      );
    items.push({
      id: "price",
      title: t("holding.price"),
      wrap: true,
      value: (
        <>
          {d.price && d.priceDate
            ? t("holding.price.on", { price: d.price, date: d.priceDate })
            : t("holding.price.none")}
          {d.lastTrade && (
            <>
              {" "}
              <Badge>{t("holding.trade")}</Badge>
            </>
          )}
          {d.stale && (
            <>
              {" "}
              <Badge stale>{t("holding.stale")}</Badge>
            </>
          )}
        </>
      ),
    });
    if (d.incomplete)
      items.push({
        id: "incomplete",
        title: d.incomplete,
        wrap: true,
        muted: true,
      });
  }
  return (
    <>
      <PageHeader
        trail={scopeTrail(scope, lists)}
        title={d?.instrument.name ?? ""}
        menu={
          d
            ? [
                {
                  label: t("holding.rename"),
                  onSelect: () => setRenaming(true),
                },
                ...(splits.menuItem ? [splits.menuItem] : []),
              ]
            : undefined
        }
      />
      {splits.top}
      {d?.chart && (
        <Section title={chartTitle} framed={false}>
          <ChartPanel
            chart={{
              ...d.chart,
              change: signedFigure(d.chart.change),
              return: signedFigure(d.chart.return),
            }}
            range={range}
            onRange={setRange}
            stale={screen.isPlaceholderData}
            label={t("chart.label", {
              name: valueChart ? d.instrument.name : t("chart.price"),
            })}
            changeLabel={t("chart.change")}
            returnLabel={t("home.return")}
            words={t(`chart.words.${range}` as MessageKey)}
            directionLabels={directionLabels}
            explain={explainChange(d.chart, range)}
            rangeLegend={t("chart.range")}
            ranges={ranges}
            rangeLabels={{ ALL: t("chart.all") }}
          />
        </Section>
      )}
      <Section
        title={t("holding.figures")}
        state={screen.isError ? "error" : d ? "ready" : "loading"}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
      >
        <List items={items} />
      </Section>
      {d?.panel && (
        <PluginFrame
          key={`${id}?${scope}`} // another holding starts at its panel
          pluginId={d.panel.pluginId}
          plugin={d.panel.plugin}
          view={d.panel.view}
          params={{ instrumentId: id, ...Object.fromEntries(scope) }}
        />
      )}
      <Section
        title={t("holding.lots")}
        state={listState(screen, d?.lots)}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
        emptyLine={t("holding.lots.empty")}
      >
        {lots &&
          (lots.length > 8 ? (
            <List
              items={lots}
              cap={8}
              seeAll={`/holdings/${encodeURIComponent(id)}/lots?${scope}`}
            />
          ) : (
            <List items={lots} />
          ))}
      </Section>
      {splits.section}
      <LatestSection
        query={screen}
        rows={d?.transactions}
        filter={`instrumentId=${encodeURIComponent(id)}${scope.size > 0 ? `&${scope}` : ""}`}
        emptyLine={t("holding.transactions.empty")}
      />
      {d && (
        <InstrumentSheet
          instrument={d.instrument}
          open={renaming}
          onClose={() => setRenaming(false)}
        />
      )}
      {splits.sheets}
    </>
  );
}
