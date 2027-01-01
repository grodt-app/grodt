import {
  Avatar,
  AvatarPreview,
  Badge,
  ChartPanel,
  Form,
  FormAlert,
  Group,
  GroupRow,
  Hero,
  List,
  PageHeader,
  Section,
  Sheet,
  Submit,
  TextField,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, isNotFound } from "../api";
import type {
  Account,
  AccountCreate,
  AccountDelete,
  AccountScreen as AccountScreenData,
  AccountUpdate,
  Choice,
} from "../api.gen";
import { ConfirmDelete } from "../ConfirmDelete";
import { currencyName, currencyOptions } from "../currency";
import { deleteLine } from "../deleteLine";
import { explainChange } from "../explain";
import { formErrors } from "../formErrors";
import { type MessageKey, t } from "../messages";
import { PluginFrame } from "../PluginView";
import {
  meQuery,
  refetchEverything,
  refetchLists,
  screenQuery,
} from "../queries";
import { ranges } from "../ranges";
import { navigate } from "../router";
import { signedFigure } from "../signed";
import { brokerageTrail } from "../trails";
import { ImportSheet } from "./Import";
import { NotFound } from "./NotFound";
import { HoldingsSection, LatestSection } from "./Sections";
import { TransactionSheet } from "./TransactionForm";

/**
 * The sheet that adds an account to the brokerage brokerageId, or edits account when given; editing also offers to
 * move it to one of brokerages.
 */
export function AccountSheet({
  open,
  onClose,
  brokerageId,
  account,
  brokerages,
}: {
  open: boolean;
  onClose: () => void;
  brokerageId: string;
  account?: Account;
  brokerages?: Choice[];
}) {
  return (
    <Sheet
      title={account ? t("account.edit") : t("account.add")}
      open={open}
      onClose={onClose}
    >
      <AccountForm
        brokerageId={brokerageId}
        account={account}
        brokerages={brokerages}
        onSaved={onClose}
      />
    </Sheet>
  );
}

function AccountForm({
  brokerageId,
  account,
  brokerages,
  onSaved,
}: {
  brokerageId: string;
  account?: Account;
  brokerages?: Choice[];
  onSaved: () => void;
}) {
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: (f: FormData) => {
      const name = String(f.get("name"));
      const currency = String(f.get("currency"));
      if (!account) {
        const body: AccountCreate = { name, brokerageId, currency };
        return api<Account>("POST", "/api/v1/accounts", body);
      }
      const body: AccountUpdate = {
        name,
        currency,
        brokerageId: f.has("brokerageId") ? String(f.get("brokerageId")) : null,
      };
      return api<Account>("PATCH", `/api/v1/accounts/${account.id}`, body);
    },
    onSuccess: async () => {
      await refetchLists(queryClient);
      onSaved();
    },
  });
  const err = save.error;
  const homeCurrency = useQuery(meQuery).data?.homeCurrency;
  const [name, setName] = useState(account?.name ?? "");
  const [currency, setCurrency] = useState(
    account?.currency ?? homeCurrency ?? "",
  );
  const [brokerage, setBrokerage] = useState(account?.brokerageId ?? "");
  const errors = formErrors(
    err,
    {
      name: "field.name.invalid",
      currency: "field.currency.invalid",
      ...(account && brokerages ? { brokerageId: "field.brokerage.gone" } : {}),
    },
    { conflict: { field: "name", message: "account.name.taken" } },
  );
  return (
    <Form error={err} onSubmit={(data) => save.mutate(data)}>
      <AvatarPreview
        avatar={
          name.trim() ? (
            <Avatar name={name} size="large" />
          ) : (
            <Avatar empty size="large" />
          )
        }
        name={name}
        placeholder={t("account.new")}
      />
      <TextField
        name="name"
        label={t("field.name")}
        value={name}
        onChange={setName}
        autoComplete="off"
        required
        error={errors.field("name")}
      />
      <Group>
        <GroupRow
          label={t("field.currency")}
          select={{
            name: "currency",
            value: currency,
            options: [["", t("field.currency.choose")], ...currencyOptions],
            onChange: setCurrency,
            required: true,
          }}
          error={errors.field("currency")}
        />
        {account && brokerages && (
          <GroupRow
            label={t("field.brokerage")}
            select={{
              name: "brokerageId",
              value: brokerage,
              options: brokerages.map((b) => [b.id, b.name]),
              onChange: setBrokerage,
            }}
            error={errors.field("brokerageId")}
          />
        )}
      </Group>
      <FormAlert message={errors.alert} />
      <Submit pending={save.isPending} needsChange={!!account}>
        {account ? t("form.save") : t("account.add")}
      </Submit>
    </Form>
  );
}

/**
 * An account: its name, its brokerage and its currency, its cash, its holdings and its latest transactions, at
 * /accounts/:id, from its one request. Under the hero, the Account panel of each plugin the user enabled
 * that has one, each in its frame, loaded by itself after the screen; a panel with no blocks, or still loading, draws
 * nothing, so that a plugin shows nothing on an account it has nothing to say about.
 */
export function AccountScreen({ id }: { id: string }) {
  const [range, setRange] = useState("ALL");
  const screen = useQuery(
    screenQuery<AccountScreenData>(`account/${encodeURIComponent(id)}`, {
      range,
    }),
  );
  const [sheet, setSheet] = useState<
    "edit" | "delete" | "transaction" | "import" | null
  >(null);
  const queryClient = useQueryClient();
  if (isNotFound(screen.error)) return <NotFound />;
  const d = screen.data;
  const a = d?.account;
  const filter = `accountId=${encodeURIComponent(id)}`;
  const close = () => setSheet(null);
  const addTransaction = () => setSheet("transaction");
  const directionLabels = {
    up: t("figure.up"),
    down: t("figure.down"),
    flat: t("figure.flat"),
  };
  return (
    <>
      <PageHeader
        trail={brokerageTrail(d?.brokerage)}
        title={a?.name ?? ""}
        menu={[
          { label: t("transaction.add"), onSelect: addTransaction },
          { label: t("import.action"), onSelect: () => setSheet("import") },
          { label: t("form.edit"), onSelect: () => setSheet("edit") },
          { label: t("form.delete"), onSelect: () => setSheet("delete") },
        ]}
      />
      {d && (
        <Hero
          label={t("hero.value")}
          value={d.hero.value}
          badge={
            d.hero.partial ? <Badge>{t("home.partial")}</Badge> : undefined
          }
        >
          <ChartPanel
            chart={{
              ...d.chart,
              change: signedFigure(d.chart.change),
              return: signedFigure(d.chart.return),
            }}
            range={range}
            onRange={setRange}
            stale={screen.isPlaceholderData}
            label={t("chart.label", { name: d.account.name })}
            changeLabel={t("chart.change")}
            returnLabel={t("home.return")}
            words={t(`chart.words.${range}` as MessageKey)}
            directionLabels={directionLabels}
            explain={explainChange(d.chart, range)}
            rangeLegend={t("chart.range")}
            ranges={ranges}
            rangeLabels={{ ALL: t("chart.all") }}
          />
        </Hero>
      )}
      {d?.panels.map((p) => (
        <PluginFrame
          key={`${p.pluginId}/${id}`} // another account starts at its panel
          pluginId={p.pluginId}
          plugin={p.plugin}
          view={p.view}
          params={{ accountId: id }}
          hideEmpty
        />
      ))}
      <Section
        title={t("account.details")}
        state={screen.isError ? "error" : d ? "ready" : "loading"}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
      >
        {d && (
          <List
            items={[
              {
                id: "brokerage",
                to: `/brokerages/${d.brokerage.id}`,
                title: t("field.brokerage"),
                value: d.brokerage.name,
              },
              {
                id: "currency",
                title: t("field.currency"),
                value: `${d.account.currency} · ${currencyName(d.account.currency)}`,
              },
            ]}
          />
        )}
      </Section>
      <HoldingsSection
        query={screen}
        rows={d?.holdings}
        cash={d?.cash}
        incomplete={d?.incomplete}
        filter={filter}
        seeAll
        byCurrency
      />
      <LatestSection
        query={screen}
        rows={d?.transactions}
        filter={filter}
        emptyLine={t("account.transactions.empty")}
        onAdd={addTransaction}
      />
      {a && d && (
        <>
          {/* Mounted as it opens, so that the form loads its lists only then. */}
          {sheet === "transaction" && (
            <TransactionSheet open onClose={close} account={a} />
          )}
          {sheet === "import" && (
            <ImportSheet open onClose={close} accountId={id} />
          )}
          <AccountSheet
            open={sheet === "edit"}
            onClose={close}
            brokerageId={a.brokerageId}
            account={a}
            brokerages={d.brokerages}
          />
          <ConfirmDelete
            title={t("account.delete")}
            line={deleteLine("account", a.name, a.transactionCount)}
            password={a.transactionCount > 0}
            open={sheet === "delete"}
            onClose={close}
            onDelete={async (f) => {
              const body: AccountDelete | undefined =
                a.transactionCount > 0
                  ? { password: String(f.get("password")) }
                  : undefined;
              await api("DELETE", `/api/v1/accounts/${a.id}`, body);
              navigate(`/brokerages/${a.brokerageId}`, true);
              await refetchEverything(queryClient);
            }}
          />
        </>
      )}
    </>
  );
}
