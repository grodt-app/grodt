import {
  Avatar,
  type AvatarIcon,
  Badge,
  Button,
  Card,
  ChangeLine,
  type DirectionLabels,
  GrowthBars,
  GrowthChart,
  Heading,
  Hero,
  Icon,
  Link,
  List,
  type ListItem,
  Menu,
  Notice,
  PageHeader,
  Section,
  Stack,
  Text,
} from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { HomeScreen, MonthLine } from "../api.gen";
import { explainChange } from "../explain";
import { t } from "../messages";
import { accountsQuery, screenQuery } from "../queries";
import { navigate } from "../router";
import { signedFigure } from "../signed";
import { lineDetail } from "./homeMonth";
import { TransactionSheet } from "./TransactionForm";

/** What a screen reader hears of each direction, after the value. */
const directionLabels: DirectionLabels = {
  up: t("figure.up"),
  down: t("figure.down"),
  flat: t("figure.flat"),
};

const investedText = (amount: string) => t("home.invested", { amount });
const growthText = (amount: string) => t("home.growth", { amount });

export function Home() {
  const home = useQuery(screenQuery<HomeScreen>("home"));
  const accounts = useQuery(accountsQuery);
  const firstAccount = accounts.data?.items[0];
  const [openLine, setOpenLine] = useState<MonthLine | null>(null);
  const data = home.data;
  const closeLine = () => setOpenLine(null);
  // Quiet, and only when something needs a look: stale data or a failed job.
  const notice = [
    data?.stale && t("home.stale"),
    !!data?.failedJobs && t("home.failed"),
  ]
    .filter(Boolean)
    .join(" ");
  const newUser =
    data !== undefined && !data.month.hasPlan && data.years.length === 0;
  const items: ListItem[] = (data?.month.lines ?? []).map((line) => {
    const base = {
      id: line.id,
      avatar: <Avatar icon={line.icon as AvatarIcon | null} />,
      title: line.portfolio ?? t("field.portfolio.none"),
      detail: lineDetail(line),
      wrap: true,
    };
    if (line.done) {
      return {
        ...base,
        value: <Icon name="tick" size="tick" label={t("home.done")} />,
      };
    }
    if (!firstAccount) return base;
    return {
      ...base,
      action: { label: t("home.invest"), onPress: () => setOpenLine(line) },
    };
  });
  return (
    <>
      <PageHeader title={t("nav.home")} />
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
      {newUser && data && (
        <Card padded>
          <Stack>
            <Heading level={2}>{t("home.start.title")}</Heading>
            <Text>{t("home.start.line")}</Text>
            <Button variant="primary" to="/plan">
              {t("home.start.add")}
            </Button>
          </Stack>
        </Card>
      )}
      {!newUser && (
        <>
          {data && (
            <Hero
              label={t("home.total")}
              value={data.total.value}
              badge={
                data.total.partial ? (
                  <Badge>{t("home.partial")}</Badge>
                ) : undefined
              }
              lines={data.incomplete ? [data.incomplete] : undefined}
            >
              <ChangeLine
                change={signedFigure(data.chart.change)}
                return={signedFigure(data.chart.return)}
                words={t("chart.words.ALL")}
                changeLabel={t("chart.change")}
                returnLabel={t("home.return")}
                directionLabels={directionLabels}
                explain={explainChange(data.chart, "ALL")}
              />
              {data.growth.length >= 2 && (
                <GrowthChart
                  points={data.growth}
                  label={t("home.chart.label")}
                  investedText={investedText}
                  growthText={growthText}
                />
              )}
            </Hero>
          )}
          <Section
            title={data?.month.name}
            state={home.isError ? "error" : data ? "ready" : "loading"}
            errorLine={t("section.error")}
            onRetry={() => home.refetch()}
            actions={
              data && (
                <Menu
                  items={[
                    {
                      label: t("home.editPlan"),
                      onSelect: () => navigate("/plan"),
                    },
                  ]}
                />
              )
            }
          >
            {data &&
              (data.month.hasPlan ? (
                data.month.lines.length === 0 ? (
                  <Text variant="body-strong">
                    {t("home.nothingDue", { month: data.month.name })}
                  </Text>
                ) : (
                  <List items={items} />
                )
              ) : (
                <Stack gap="sm">
                  <Text variant="body-strong">{t("home.noPlan")}</Text>
                  <Button variant="primary" to="/plan">
                    {t("home.setUpPlan")}
                  </Button>
                </Stack>
              ))}
          </Section>
          {data && data.years.length > 0 && (
            <Section title={t("home.years")} framed={false}>
              <Card padded>
                <GrowthBars
                  bars={data.years.map((year) => ({
                    label: year.year,
                    invested: year.invested,
                    growth: year.growth,
                  }))}
                  label={t("home.years.label")}
                  investedText={investedText}
                  growthText={growthText}
                />
              </Card>
            </Section>
          )}
        </>
      )}
      {openLine && firstAccount && (
        <TransactionSheet
          open
          onClose={closeLine}
          account={firstAccount}
          portfolioId={openLine.portfolioId ?? undefined}
        />
      )}
    </>
  );
}
