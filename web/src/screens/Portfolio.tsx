import {
  Avatar,
  type AvatarIcon,
  AvatarPreview,
  Badge,
  Card,
  ChartPanel,
  Donut,
  type DonutColor,
  Form,
  FormAlert,
  Group,
  GroupRow,
  Hero,
  IconButton,
  IconPicker,
  type IconPickerGroup,
  Inline,
  Legend,
  List,
  PageHeader,
  RadioList,
  Section,
  SegmentedControl,
  SelectField,
  Sheet,
  SheetPage,
  Submit,
  Text,
  TextField,
  VisuallyHidden,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { api, isNotFound } from "../api";
import {
  type Allocation,
  type Choice,
  type List as ListData,
  type Portfolio,
  type PortfolioCreate,
  type PortfolioDelete,
  type PortfolioOrder,
  type PortfolioScreen as PortfolioScreenData,
  type PortfolioUpdate,
  portfolioIcons,
} from "../api.gen";
import { ConfirmDelete } from "../ConfirmDelete";
import { currencyName, currencyOptions } from "../currency";
import { deleteLine } from "../deleteLine";
import { explainChange } from "../explain";
import { formErrors } from "../formErrors";
import { type MessageKey, t } from "../messages";
import {
  accountsQuery,
  meQuery,
  refetchEverything,
  refetchPortfolios,
  screenQuery,
} from "../queries";
import { ranges } from "../ranges";
import { navigate } from "../router";
import { signedFigure } from "../signed";
import { wealthTrail } from "../trails";
import { NotFound } from "./NotFound";
import { HoldingsSection, LatestSection, listState } from "./Sections";
import { TransactionSheet } from "./TransactionForm";

/** The icons by group, in the order the picker shows them. */
const iconGroups = Object.entries(portfolioIcons).reduce(
  (groups, [icon, group]) => {
    const last = groups.at(-1);
    if (last?.[0] === group) last[1].push(icon);
    else groups.push([group, [icon]]);
    return groups;
  },
  [] as [string, string[]][],
);

/** The accessible name of a portfolio icon, such as "Wallet". */
export const iconLabel = (icon: string) => t(`icon.${icon}` as MessageKey);

/** The sheet that adds a portfolio, or edits portfolio when given. */
export function PortfolioSheet({
  open,
  onClose,
  portfolio,
}: {
  open: boolean;
  onClose: () => void;
  portfolio?: Portfolio;
}) {
  const [page, setPage] = useState<"form" | "icon">("form");
  useEffect(() => {
    if (!open) setPage("form");
  }, [open]);
  return (
    <Sheet
      title={
        page === "icon"
          ? t("field.icon")
          : portfolio
            ? t("portfolio.edit")
            : t("portfolio.add")
      }
      open={open}
      onClose={onClose}
      onBack={page === "icon" ? () => setPage("form") : undefined}
    >
      <PortfolioForm
        portfolio={portfolio}
        onSaved={onClose}
        page={page}
        onPage={setPage}
      />
    </Sheet>
  );
}

function PortfolioForm({
  portfolio,
  onSaved,
  page,
  onPage,
}: {
  portfolio?: Portfolio;
  onSaved: () => void;
  page: "form" | "icon";
  onPage: (page: "form" | "icon") => void;
}) {
  const queryClient = useQueryClient();
  const homeCurrency = useQuery(meQuery).data?.homeCurrency;
  const [name, setName] = useState(portfolio?.name ?? "");
  const [icon, setIcon] = useState<AvatarIcon | null>(
    (portfolio?.icon as AvatarIcon | null) ?? null,
  );
  const [currency, setCurrency] = useState(
    portfolio?.currency ?? homeCurrency ?? "",
  );
  const [longTerm, setLongTerm] = useState(portfolio?.longTerm ?? true);
  const save = useMutation({
    mutationFn: (f: FormData) => {
      const body: PortfolioCreate & PortfolioUpdate = {
        name: String(f.get("name")),
        icon: String(f.get("icon") ?? "") || null,
        currency: String(f.get("currency")),
        longTerm: f.has("longTerm"),
      };
      return portfolio
        ? api<Portfolio>("PATCH", `/api/v1/portfolios/${portfolio.id}`, body)
        : api<Portfolio>("POST", "/api/v1/portfolios", body);
    },
    onSuccess: async () => {
      await refetchPortfolios(queryClient);
      onSaved();
    },
  });
  const err = save.error;
  const errors = formErrors(
    err,
    {
      name: "field.name.invalid",
      icon: "field.icon.invalid",
      currency: "field.currency.invalid",
    },
    { conflict: { field: "name", message: "portfolio.name.taken" } },
  );
  const iconError = errors.field("icon");
  const groups: IconPickerGroup[] = iconGroups.map(([group, icons]) => ({
    label: t(`iconGroup.${group}` as MessageKey),
    choices: icons.map((icon) => ({
      icon: icon as AvatarIcon,
      label: iconLabel(icon),
    })),
  }));
  return (
    <Form error={err} onSubmit={(data) => save.mutate(data)}>
      <SheetPage hidden={page !== "form"}>
        <AvatarPreview
          avatar={<Avatar icon={icon} size="large" />}
          name={name}
          placeholder={t("portfolio.new")}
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
            label={t("field.icon")}
            value={icon ? iconLabel(icon) : t("field.icon.default")}
            avatar={<Avatar icon={icon} size="mini" />}
            onPress={() => onPage("icon")}
          />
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
          <GroupRow
            label={t("field.longTerm")}
            hint={t("field.longTerm.hint")}
            toggle={{
              name: "longTerm",
              checked: longTerm,
              onChange: setLongTerm,
            }}
          />
        </Group>
        {iconError && (
          <Text variant="label" tone="danger">
            {iconError}
          </Text>
        )}
        <FormAlert message={errors.alert} />
        <Submit pending={save.isPending} needsChange={!!portfolio}>
          {portfolio ? t("form.save") : t("portfolio.add")}
        </Submit>
      </SheetPage>
      <SheetPage hidden={page !== "icon"}>
        <IconPicker
          name="icon"
          groups={groups}
          value={icon}
          onChange={setIcon}
          none={{
            label: t("field.icon.default"),
            hint: t("field.icon.default.hint"),
          }}
          onChoose={() => onPage("form")}
        />
      </SheetPage>
    </Form>
  );
}

/** What the reorder sheet shows of a portfolio. */
type Ordered = Pick<Portfolio, "id" | "name" | "icon">;

/** The sheet that puts portfolios in a new order, with a move-up and a move-down button per row. */
export function ReorderSheet({
  open,
  onClose,
  portfolios,
}: {
  open: boolean;
  onClose: () => void;
  portfolios: Ordered[];
}) {
  return (
    <Sheet title={t("portfolio.reorder")} open={open} onClose={onClose}>
      <ReorderForm portfolios={portfolios} onSaved={onClose} />
    </Sheet>
  );
}

function ReorderForm({
  portfolios,
  onSaved,
}: {
  portfolios: Ordered[];
  onSaved: () => void;
}) {
  const [order, setOrder] = useState(portfolios);
  const [moved, setMoved] = useState<{ id: string; up: boolean } | null>(null);
  const buttons = useRef(
    new Map<
      string,
      { up?: HTMLButtonElement | null; down?: HTMLButtonElement | null }
    >(),
  );
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: () => {
      const body: PortfolioOrder = { ids: order.map((p) => p.id) };
      return api<ListData<Portfolio>>("PUT", "/api/v1/portfolios/order", body);
    },
    onSuccess: async () => {
      await refetchPortfolios(queryClient);
      onSaved();
    },
  });
  const errors = formErrors(save.error, {});
  // Focus stays on the button just used, or on the row's other one when that one is now disabled at an end.
  useEffect(() => {
    if (!moved) return;
    const row = buttons.current.get(moved.id);
    const same = moved.up ? row?.up : row?.down;
    const other = moved.up ? row?.down : row?.up;
    (same && !same.disabled ? same : other)?.focus();
  }, [moved]);
  const move = (i: number, up: boolean) => {
    const next = [...order];
    const j = up ? i - 1 : i + 1;
    [next[i], next[j]] = [next[j], next[i]];
    setOrder(next);
    setMoved({ id: order[i].id, up });
  };
  const movedIndex = moved ? order.findIndex((p) => p.id === moved.id) : -1;
  const unchanged = order.every((p, i) => p.id === portfolios[i].id);
  const keep =
    (id: string, direction: "up" | "down") =>
    (element: HTMLButtonElement | null) => {
      const row = buttons.current.get(id) ?? {};
      row[direction] = element;
      buttons.current.set(id, row);
    };
  return (
    <Form onSubmit={() => save.mutate()}>
      <List
        lifted={moved?.id}
        items={order.map((p, i) => ({
          id: p.id,
          avatar: <Avatar icon={p.icon as AvatarIcon | null} />,
          title: p.name,
          actions: (
            <Inline gap="xs">
              <IconButton
                ref={keep(p.id, "up")}
                icon="chevron-up"
                label={t("portfolio.reorder.up", { name: p.name })}
                disabled={i === 0}
                onPress={() => move(i, true)}
              />
              <IconButton
                ref={keep(p.id, "down")}
                icon="chevron-down"
                label={t("portfolio.reorder.down", { name: p.name })}
                disabled={i === order.length - 1}
                onPress={() => move(i, false)}
              />
            </Inline>
          ),
        }))}
      />
      <VisuallyHidden role="status">
        {movedIndex >= 0 &&
          t("portfolio.reorder.moved", {
            name: order[movedIndex].name,
            position: String(movedIndex + 1),
            count: String(order.length),
          })}
      </VisuallyHidden>
      <FormAlert message={errors.alert} />
      <Submit pending={save.isPending} blocked={unchanged}>
        {t("form.save")}
      </Submit>
    </Form>
  );
}

/**
 * What becomes of the transactions of portfolio when it is deleted: moved to one of others (offered only when there
 * are others), kept with no portfolio, or deleted. Under the choice it says how many transfers inside one account the
 * move or the keep removes, as their two rows would end in one place.
 */
function TransactionsChoice({
  portfolio,
  others,
  error,
}: {
  portfolio: Portfolio;
  others: Choice[];
  error: Error | null;
}) {
  const [choice, setChoice] = useState("");
  const [moveTo, setMoveTo] = useState(others[0]?.id ?? "");
  const target = choice === "move" ? moveTo : choice === "keep" ? null : "";
  const removed =
    portfolio.innerTransfers.find((i) => i.portfolioId === target)?.count ?? 0;
  const other = others.find((o) => o.id === target)?.name;
  const params = {
    name: portfolio.name,
    other: other ?? "",
    count: String(removed),
  };
  const errors = formErrors(error, {
    transactions: "portfolio.delete.choice.invalid",
    moveTo: "portfolio.delete.moveTo.invalid",
  });
  const values =
    others.length > 0
      ? (["move", "keep", "delete"] as const)
      : (["keep", "delete"] as const);
  return (
    <>
      <RadioList
        legend={t("portfolio.delete.choice")}
        name="transactions"
        value={choice}
        options={values.map((value): [string, string] => [
          value,
          t(`portfolio.delete.${value}`),
        ])}
        onChange={setChoice}
        required
        error={errors.field("transactions")}
      />
      {choice === "move" && (
        <SelectField
          name="moveTo"
          label={t("portfolio.delete.moveTo")}
          value={moveTo}
          onChange={setMoveTo}
          options={others.map((o): [string, string] => [o.id, o.name])}
          error={errors.field("moveTo")}
        />
      )}
      <Text variant="label" tone="muted" role="status">
        {removed > 0 &&
          t(
            target === null
              ? removed === 1
                ? "portfolio.delete.removed.none.one"
                : "portfolio.delete.removed.none"
              : removed === 1
                ? "portfolio.delete.removed.one"
                : "portfolio.delete.removed",
            params,
          )}
      </Text>
    </>
  );
}

/** The colour of a slice that is not an instrument: an instrument takes the next of --series-1 to 7. */
const sliceColors: Record<string, DonutColor> = {
  stocks: "series-1",
  bonds: "series-2",
  cash: "series-cash",
  other: "series-other",
};

/**
 * A portfolio's allocation: the mix of its value by instrument or by asset class, as a donut and a legend whose
 * instruments open their holding. Back switches the section to the holdings.
 */
function AllocationSection({
  query,
  allocation,
  incomplete,
  filter,
  back,
}: {
  query: { isError: boolean; refetch: () => unknown };
  allocation: Allocation | undefined;
  incomplete: string | null | undefined;
  filter: string;
  back: ReactNode;
}) {
  const [by, setBy] = useState("instrument");
  let instruments = 0;
  const slices = (
    by === "class" ? allocation?.classes : allocation?.instruments
  )?.map((s) => ({
    ...s,
    color:
      s.key === "instrument"
        ? (`series-${++instruments}` as DonutColor)
        : (sliceColors[s.key] ?? "series-other"),
  }));
  return (
    <Section
      title={t("allocation.title")}
      state={listState(query, slices)}
      errorLine={t("section.error")}
      onRetry={() => query.refetch()}
      emptyLine={t("allocation.empty")}
      framed={false}
      actions={back}
    >
      {slices && (
        <Card padded>
          <SegmentedControl
            legend={t("allocation.by")}
            name="allocation-by"
            value={by}
            options={[
              ["instrument", t("allocation.by.instrument")],
              ["class", t("allocation.by.class")],
            ]}
            onChange={setBy}
          />
          <Donut
            slices={slices.map((s) => ({
              key: s.id ?? s.key,
              ratio: s.ratio,
              color: s.color,
            }))}
          />
          <Legend
            items={slices.map((s) => ({
              key: s.id ?? s.key,
              label: s.name ?? t(`allocation.${s.key}` as MessageKey),
              color: s.color,
              value: s.share,
              second: s.value,
              to: s.id ? `/holdings/${s.id}?${filter}` : undefined,
            }))}
          />
          {allocation?.partial && incomplete && (
            <List
              items={[
                {
                  id: "incomplete",
                  title: incomplete,
                  wrap: true,
                  muted: true,
                },
              ]}
            />
          )}
        </Card>
      )}
    </Section>
  );
}

/**
 * A portfolio: its icon, name and currency, its holdings with its cash and its latest
 * transactions, at /portfolios/:id, from its one request; its holdings' heading switches it to its
 * allocation, and back; its Transactions header adds a transaction to it, into the user's first account until another
 * is chosen.
 */
export function PortfolioScreen({ id }: { id: string }) {
  const [range, setRange] = useState("ALL");
  const screen = useQuery(
    screenQuery<PortfolioScreenData>(`portfolio/${encodeURIComponent(id)}`, {
      range,
    }),
  );
  const [sheet, setSheet] = useState<"edit" | "delete" | "transaction" | null>(
    null,
  );
  const [view, setView] = useState<"holdings" | "allocation">("holdings");
  const queryClient = useQueryClient();
  const accounts = useQuery(accountsQuery);
  const firstAccount = accounts.data?.items[0];
  if (isNotFound(screen.error)) return <NotFound />;
  const filter = `portfolioId=${encodeURIComponent(id)}`;
  const d = screen.data;
  const p = d?.portfolio;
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
        title={p?.name ?? ""}
        avatar={
          p && (
            <Avatar
              icon={p.icon as AvatarIcon | null}
              size="medium"
              tone="soft"
            />
          )
        }
        line={p ? `${p.currency} · ${currencyName(p.currency)}` : undefined}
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
            label={t("chart.label", { name: d.portfolio.name })}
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
      {view === "holdings" ? (
        <HoldingsSection
          query={screen}
          rows={d?.holdings}
          cash={d?.cash}
          incomplete={d?.incomplete}
          filter={filter}
          seeAll
          actions={
            (d?.allocation?.instruments.length ?? 0) > 0 ? (
              <IconButton
                icon="pie"
                label={t("portfolio.allocation.show")}
                onPress={() => setView("allocation")}
              />
            ) : undefined
          }
        />
      ) : (
        <AllocationSection
          query={screen}
          allocation={d?.allocation}
          incomplete={d?.incomplete}
          filter={filter}
          back={
            <IconButton
              icon="list"
              label={t("portfolio.holdings.show")}
              onPress={() => setView("holdings")}
            />
          }
        />
      )}
      <LatestSection
        query={screen}
        rows={d?.transactions}
        filter={filter}
        emptyLine={t("portfolio.transactions.empty")}
        onAdd={firstAccount ? () => setSheet("transaction") : undefined}
      />
      {d && p && (
        <>
          {/* Mounted as it opens, so that the form loads its lists only then. */}
          {sheet === "transaction" && firstAccount && (
            <TransactionSheet
              open
              onClose={close}
              account={firstAccount}
              portfolioId={p.id}
            />
          )}
          <PortfolioSheet
            open={sheet === "edit"}
            onClose={close}
            portfolio={p}
          />
          <ConfirmDelete
            title={t("portfolio.delete")}
            line={deleteLine("portfolio", p.name, p.transactionCount)}
            password={p.transactionCount > 0}
            fields={["transactions", "moveTo"]}
            open={sheet === "delete"}
            onClose={close}
            onDelete={async (f) => {
              const choice = String(f.get("transactions"));
              const body: PortfolioDelete | undefined =
                p.transactionCount > 0
                  ? {
                      password: String(f.get("password")),
                      transactions: choice,
                      moveTo:
                        choice === "move" ? String(f.get("moveTo")) : null,
                    }
                  : undefined;
              await api("DELETE", `/api/v1/portfolios/${p.id}`, body);
              navigate("/wealth", true);
              await refetchEverything(queryClient);
            }}
          >
            {(err) =>
              p.transactionCount > 0 && (
                <TransactionsChoice
                  portfolio={p}
                  others={d.others}
                  error={err}
                />
              )
            }
          </ConfirmDelete>
        </>
      )}
    </>
  );
}
