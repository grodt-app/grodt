import {
  Button,
  Link,
  List,
  type ListItem,
  PageHeader,
  Section,
} from "@grodt/piggybank";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, isNotFound } from "../api";
import type { TransactionScreen as Screen } from "../api.gen";
import { ConfirmDelete } from "../ConfirmDelete";
import { t } from "../messages";
import {
  accountsQuery,
  brokeragesQuery,
  meQuery,
  portfoliosQuery,
  refetchLedger,
} from "../queries";
import { navigate } from "../router";
import { underAccount } from "../trails";
import { InstrumentSheet } from "./Instrument";
import { NotFound } from "./NotFound";
import { shortfallLine, TransactionSheet } from "./TransactionForm";
import { typeName } from "./transactionTypes";

/**
 * A transaction: its type, amount (the signed quantity, for a transfer of units), date, account and brokerage,
 * portfolio, the other side of a transfer, instrument, quantity, unit price and fees (for a buy, a sell or a transfer
 * of units), settlement (for an income, a buy or a sell), at /transactions/:id, with Edit and Delete. It
 * reads its screen endpoint, formatted by the server; the edit form reads its pickers. After a delete it goes to the
 * transaction's account, where it was listed.
 */
export function TransactionScreen({ id }: { id: string }) {
  const screen = useQuery({
    queryKey: ["screens", "transaction", id],
    queryFn: () =>
      api<Screen>(
        "GET",
        `/api/v1/screens/transaction/${encodeURIComponent(id)}`,
      ),
  });
  // The edit form's account, and the names a refused delete gives.
  const accounts = useQuery(accountsQuery);
  const brokerages = useQuery(brokeragesQuery);
  const portfolios = useQuery(portfoliosQuery);
  const me = useQuery(meQuery);
  const [sheet, setSheet] = useState<"edit" | "delete" | "instrument" | null>(
    null,
  );
  const queryClient = useQueryClient();
  if (isNotFound(screen.error)) return <NotFound />;
  const s = screen.data;
  const tx = s?.form.transaction;
  const instrument = s?.form.instrument;
  const account = accounts.data?.items.find((a) => a.id === tx?.accountId);
  const close = () => setSheet(null);
  const items: ListItem[] = [];
  if (s) {
    items.push({
      id: "amount",
      title: t(s.units ? "field.quantity" : "field.amount"),
      value: s.amount,
    });
    if (s.worth)
      items.push({
        id: "worth",
        title: t("field.amount.worth"),
        value: s.worth,
      });
    if (s.exchange)
      items.push({
        id: "exchange",
        title: t("exchange.exchanged"),
        value: s.exchange,
      });
    items.push({ id: "date", title: t("field.date"), value: s.date });
    items.push({
      id: "account",
      title: t("field.account"),
      value: <Link to={`/accounts/${s.account.id}`}>{s.account.name}</Link>,
      wrap: true,
    });
    items.push({
      id: "portfolio",
      title: t("field.portfolio"),
      value: s.portfolio ? (
        <Link to={`/portfolios/${s.portfolio.id}`}>{s.portfolio.name}</Link>
      ) : (
        t("field.portfolio.none")
      ),
      wrap: true,
    });
    if (s.counterpart)
      items.push({
        id: "counterpart",
        title: t(s.type === "transferOut" ? "field.to" : "field.from"),
        value: (
          <Link to={`/transactions/${s.counterpart.id}`}>
            {s.counterpart.name}
          </Link>
        ),
        wrap: true,
      });
    if (s.instrument)
      items.push({
        id: "instrument",
        title: t("field.instrument"),
        value: (
          <Button
            variant="text"
            label={t("instrument.open", { name: s.instrument.name })}
            onPress={() => setSheet("instrument")}
          >
            {s.instrument.name}
          </Button>
        ),
      });
    if (s.quantity)
      items.push({
        id: "quantity",
        title: t("field.quantity"),
        value: s.quantity,
      });
    if (s.price)
      items.push({ id: "price", title: t("field.price"), value: s.price });
    if (s.fees)
      items.push({ id: "fees", title: t("field.fees"), value: s.fees });
    if (s.type === "buy")
      items.push({
        id: "settlement",
        title: t("field.settlement.buy"),
        value:
          s.settlement === "cash"
            ? t("field.settlement.buy.cash")
            : t("field.settlement.buy.external"),
      });
    else if (s.type === "income" || s.type === "sell")
      items.push({
        id: "settlement",
        title: t(
          s.type === "sell" ? "field.settlement.sell" : "field.settlement",
        ),
        value:
          s.settlement === "cash"
            ? t("field.settlement.cash")
            : t("field.settlement.external"),
      });
  }
  return (
    <>
      <PageHeader
        trail={underAccount(
          accounts.data?.items.find((a) => a.id === s?.account.id),
          brokerages.data?.items,
        )}
        title={s ? typeName(s.exchange ? "exchange" : s.type) : ""}
        menu={[
          { label: t("form.edit"), onSelect: () => setSheet("edit") },
          { label: t("form.delete"), onSelect: () => setSheet("delete") },
        ]}
      />
      <Section
        title={t("transaction.details")}
        state={screen.isError ? "error" : s ? "ready" : "loading"}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
      >
        <List items={items} />
      </Section>
      {instrument && (
        <InstrumentSheet
          instrument={instrument}
          open={sheet === "instrument"}
          onClose={close}
        />
      )}
      {tx && account && portfolios.data && accounts.data && (
        <>
          <TransactionSheet
            open={sheet === "edit"}
            onClose={close}
            transaction={tx}
            account={account}
          />
          <ConfirmDelete
            title={t("transaction.delete")}
            line={t(
              tx.counterpart
                ? "transfer.delete.line"
                : "transaction.delete.line",
            )}
            explain={(e) =>
              e.shortfall &&
              shortfallLine(
                e.shortfall,
                accounts.data.items,
                portfolios.data.items,
                instrument ? [instrument] : [],
                me.data?.locale,
              )
            }
            open={sheet === "delete"}
            onClose={close}
            onDelete={async () => {
              await api("DELETE", `/api/v1/transactions/${tx.id}`);
              navigate(`/accounts/${tx.accountId}`, true);
              await refetchLedger(queryClient);
            }}
          />
        </>
      )}
    </>
  );
}
