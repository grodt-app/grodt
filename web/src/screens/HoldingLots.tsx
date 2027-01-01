import { List, PageHeader, Section } from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { isNotFound } from "../api";
import type { HoldingScreen as HoldingScreenData } from "../api.gen";
import { t } from "../messages";
import {
  accountsQuery,
  brokeragesQuery,
  portfoliosQuery,
  screenQuery,
} from "../queries";
import { useSearch } from "../router";
import { scopeTrail } from "../trails";
import { lotRows, scopeOf } from "./Holding";
import { NotFound } from "./NotFound";
import { listState } from "./Sections";

/**
 * Every lot of a holding, at /holdings/:id/lots, in the scope of the address's query and whatever the range: the same
 * request as the Holding screen, which shows its first 8 and "See all" here.
 */
export function HoldingLotsScreen({ id }: { id: string }) {
  const scope = scopeOf(useSearch());
  const screen = useQuery(
    screenQuery<HoldingScreenData>(`holding/${encodeURIComponent(id)}`, {
      ...Object.fromEntries(scope),
      range: "ALL",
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
  if (isNotFound(screen.error)) return <NotFound />;
  const d = screen.data;
  return (
    <>
      <PageHeader
        trail={
          d
            ? [
                ...scopeTrail(scope, lists),
                {
                  label: d.instrument.name,
                  to: `/holdings/${encodeURIComponent(id)}?${scope}`,
                },
              ]
            : scopeTrail(scope, lists)
        }
        title={t("holding.lots")}
      />
      <Section
        title={d?.instrument.name ?? t("holding.lots")}
        state={listState(screen, d?.lots)}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
        emptyLine={t("holding.lots.empty")}
      >
        {d && <List items={lotRows(d.lots)} />}
      </Section>
    </>
  );
}
