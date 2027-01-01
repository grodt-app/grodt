import {
  Avatar,
  type AvatarIcon,
  Badge,
  ChartPanel,
  Columns,
  type DirectionLabels,
  Figure,
  Hero,
  Link,
  List,
  Menu,
  Notice,
  PageHeader,
  Section,
  Stack,
  Text,
} from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import type { ScreenRow, WealthScreen } from "../api.gen";
import { explainChange } from "../explain";
import { type MessageKey, t } from "../messages";
import { screenQuery } from "../queries";
import { ranges } from "../ranges";
import { signedFigure } from "../signed";
import { BrokerageSheet } from "./Brokerage";
import { PortfolioSheet, ReorderSheet } from "./Portfolio";
import { listState } from "./Sections";

/** Wealth's one request, its chart over range: everything it shows, formatted by the server in the user's locale. */
const wealthQuery = (range: string) =>
  screenQuery<WealthScreen>("wealth", { range });

/** What a screen reader hears of each direction, after the value. */
const directionLabels: DirectionLabels = {
  up: t("figure.up"),
  down: t("figure.down"),
  flat: t("figure.flat"),
};

/** The rows of a section of Wealth, each opening path + its id. */
const rows = (
  items: ScreenRow[],
  path: string,
  avatar: (r: ScreenRow) => ReactNode,
) =>
  items.map((r) => ({
    id: r.id,
    to: `${path}/${r.id}`,
    title: r.name,
    detail: r.detail,
    badge: r.partial ? <Badge>{t("home.partial")}</Badge> : undefined,
    avatar: avatar(r),
    value: (
      <Stack gap="hair" align="end">
        <Text variant="body-strong">{r.value}</Text>
        <Figure
          figure={signedFigure(r.return)}
          size="small"
          directionLabels={directionLabels}
        />
      </Stack>
    ),
  }));

export function Wealth() {
  const [range, setRange] = useState("ALL");
  const wealth = useQuery(wealthQuery(range));
  const [sheet, setSheet] = useState<
    "brokerage" | "portfolio" | "reorder" | null
  >(null);
  const close = () => setSheet(null);
  const data = wealth.data;
  const state = (items: ScreenRow[] | undefined) => listState(wealth, items);
  const retry = () => wealth.refetch();
  // Quiet, and only when something needs a look: stale data or a failed job.
  const notice = [
    data?.stale && t("home.stale"),
    !!data?.failedJobs && t("home.failed"),
  ]
    .filter(Boolean)
    .join(" ");
  const hero = data?.hero;
  return (
    <>
      <PageHeader title={t("nav.wealth")} />
      {notice && (
        <Notice>
          <Link to="/settings/jobs">{notice}</Link>
        </Notice>
      )}
      {data?.noProvider && (
        <Notice>
          <Link to="/settings/plugins">{t("home.noProvider")}</Link>
        </Notice>
      )}
      {hero && (
        <Hero
          label={t("wealth.total")}
          value={hero.value}
          badge={hero.partial ? <Badge>{t("home.partial")}</Badge> : undefined}
          lines={data.incomplete ? [data.incomplete] : undefined}
        >
          <ChartPanel
            chart={{
              ...data.chart,
              change: signedFigure(data.chart.change),
              return: signedFigure(data.chart.return),
            }}
            range={range}
            onRange={setRange}
            stale={wealth.isPlaceholderData}
            label={t("chart.label", { name: t("wealth.total") })}
            sparkline
            changeLabel={t("chart.change")}
            returnLabel={t("home.return")}
            words={t(`chart.words.${range}` as MessageKey)}
            directionLabels={directionLabels}
            explain={explainChange(data.chart, range)}
            rangeLegend={t("chart.range")}
            ranges={ranges}
            rangeLabels={{ ALL: t("chart.all") }}
          />
        </Hero>
      )}
      <Columns>
        <Section
          title={t("home.portfolios")}
          state={state(data?.portfolios)}
          errorLine={t("section.error")}
          onRetry={retry}
          emptyLine={t("home.portfolios.empty")}
          onAdd={() => setSheet("portfolio")}
          addLabel={t("home.portfolios.add")}
          emptyAddLabel={t("section.add")}
          actions={
            data &&
            data.portfolios.length > 1 && (
              <Menu
                items={[
                  {
                    label: t("portfolio.reorder"),
                    onSelect: () => setSheet("reorder"),
                  },
                ]}
              />
            )
          }
        >
          {data && (
            <List
              items={rows(data.portfolios, "/portfolios", (p) => (
                <Avatar icon={p.icon as AvatarIcon | null} />
              ))}
            />
          )}
        </Section>
        <Section
          title={t("home.brokerages")}
          state={state(data?.brokerages)}
          errorLine={t("section.error")}
          onRetry={retry}
          emptyLine={t("home.brokerages.empty")}
          onAdd={() => setSheet("brokerage")}
          addLabel={t("home.brokerages.add")}
          emptyAddLabel={t("section.add")}
        >
          {data && (
            <List
              items={rows(data.brokerages, "/brokerages", (b) => (
                <Avatar name={b.name} />
              ))}
            />
          )}
        </Section>
      </Columns>
      <BrokerageSheet open={sheet === "brokerage"} onClose={close} />
      <PortfolioSheet open={sheet === "portfolio"} onClose={close} />
      {data && (
        <ReorderSheet
          open={sheet === "reorder"}
          onClose={close}
          portfolios={data.portfolios}
        />
      )}
    </>
  );
}
