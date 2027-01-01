import {
  Avatar,
  AvatarPreview,
  Badge,
  ChartPanel,
  Form,
  FormAlert,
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
  Brokerage,
  BrokerageCreate,
  BrokerageScreen as BrokerageScreenData,
  BrokerageUpdate,
} from "../api.gen";
import { ConfirmDelete } from "../ConfirmDelete";
import { explainChange } from "../explain";
import { formErrors } from "../formErrors";
import { type MessageKey, t } from "../messages";
import { refetchLists, screenQuery } from "../queries";
import { ranges } from "../ranges";
import { navigate } from "../router";
import { signedFigure } from "../signed";
import { wealthTrail } from "../trails";
import { AccountSheet } from "./Account";
import { NotFound } from "./NotFound";
import { CashSection, LatestSection, listState } from "./Sections";

/** The sheet that adds a brokerage, or edits brokerage when given. */
export function BrokerageSheet({
  open,
  onClose,
  brokerage,
}: {
  open: boolean;
  onClose: () => void;
  brokerage?: Brokerage;
}) {
  return (
    <Sheet
      title={brokerage ? t("brokerage.edit") : t("brokerage.add")}
      open={open}
      onClose={onClose}
    >
      <BrokerageForm brokerage={brokerage} onSaved={onClose} />
    </Sheet>
  );
}

function BrokerageForm({
  brokerage,
  onSaved,
}: {
  brokerage?: Brokerage;
  onSaved: () => void;
}) {
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: (name: string) => {
      const body: BrokerageCreate & BrokerageUpdate = { name };
      return brokerage
        ? api<Brokerage>("PATCH", `/api/v1/brokerages/${brokerage.id}`, body)
        : api<Brokerage>("POST", "/api/v1/brokerages", body);
    },
    onSuccess: async () => {
      await refetchLists(queryClient);
      onSaved();
    },
  });
  const [name, setName] = useState(brokerage?.name ?? "");
  const errors = formErrors(
    save.error,
    { name: "field.name.invalid" },
    { conflict: { field: "name", message: "brokerage.name.taken" } },
  );
  return (
    <Form
      error={save.error}
      onSubmit={(data) => save.mutate(String(data.get("name")))}
    >
      <AvatarPreview
        avatar={
          name.trim() ? (
            <Avatar name={name} size="large" />
          ) : (
            <Avatar empty size="large" />
          )
        }
        name={name}
        placeholder={t("brokerage.new")}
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
      <FormAlert message={errors.alert} />
      <Submit pending={save.isPending} needsChange={!!brokerage}>
        {brokerage ? t("form.save") : t("brokerage.add")}
      </Submit>
    </Form>
  );
}

/** A brokerage, its accounts, its cash and its latest transactions, at /brokerages/:id, from its one request. */
export function BrokerageScreen({ id }: { id: string }) {
  const [range, setRange] = useState("ALL");
  const screen = useQuery(
    screenQuery<BrokerageScreenData>(`brokerage/${encodeURIComponent(id)}`, {
      range,
    }),
  );
  const [sheet, setSheet] = useState<"add" | "edit" | "delete" | null>(null);
  const queryClient = useQueryClient();
  if (isNotFound(screen.error)) return <NotFound />;
  const d = screen.data;
  const b = d?.brokerage;
  const filter = `brokerageId=${encodeURIComponent(id)}`;
  const close = () => setSheet(null);
  const directionLabels = {
    up: t("figure.up"),
    down: t("figure.down"),
    flat: t("figure.flat"),
  };
  return (
    <>
      <PageHeader
        trail={wealthTrail()}
        title={b?.name ?? ""}
        menu={[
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
          lines={d.incomplete ? [d.incomplete] : undefined}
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
            label={t("chart.label", { name: d.brokerage.name })}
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
      <Section
        title={t("brokerage.accountsSection")}
        state={listState(screen, d?.accounts)}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
        emptyLine={t("brokerage.accountsSection.empty")}
        onAdd={() => setSheet("add")}
        addLabel={t("account.add")}
        emptyAddLabel={t("section.add")}
      >
        {d && (
          <List
            items={d.accounts.map((a) => ({
              id: a.id,
              to: `/accounts/${a.id}`,
              title: a.name,
              detail: a.detail,
            }))}
          />
        )}
      </Section>
      <CashSection query={screen} rows={d?.cash} />
      <LatestSection
        query={screen}
        rows={d?.transactions}
        filter={filter}
        emptyLine={t("brokerage.transactions.empty")}
      />
      {b && (
        <>
          <BrokerageSheet
            open={sheet === "edit"}
            onClose={close}
            brokerage={b}
          />
          <AccountSheet
            open={sheet === "add"}
            onClose={close}
            brokerageId={b.id}
          />
          <ConfirmDelete
            title={t("brokerage.delete")}
            line={t("brokerage.delete.line", { name: b.name })}
            refusal={t("brokerage.delete.refused")}
            open={sheet === "delete"}
            onClose={close}
            onDelete={async () => {
              await api("DELETE", `/api/v1/brokerages/${b.id}`);
              navigate("/wealth", true);
              await refetchLists(queryClient);
            }}
          />
        </>
      )}
    </>
  );
}
