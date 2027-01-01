import {
  Button,
  type Choice,
  ChoiceList,
  decimalText,
  Form,
  FormAlert,
  Group,
  GroupRow,
  HiddenField,
  type IconName,
  Sheet,
  SheetPage,
  Submit,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type Dispatch, type SetStateAction, useState } from "react";
import { ApiError, api, newKey } from "../api";
import type {
  Account,
  Brokerage,
  Cash,
  Holdings,
  Instrument,
  List,
  Portfolio,
  Shortfall,
  Transaction,
  TransactionEntry,
} from "../api.gen";
import { currencies } from "../api.gen";
import { formError, formErrors } from "../formErrors";
import { type MessageKey, t } from "../messages";
import {
  formatDate,
  formatMoney,
  formatQuantity,
  readDecimal,
  todayIn,
} from "../money";
import { PluginFrame } from "../PluginView";
import {
  accountsQuery,
  brokeragesQuery,
  instrumentsQuery,
  meQuery,
  pluginUIQuery,
  portfoliosQuery,
  refetchLedger,
} from "../queries";
import { CashForm, type ExchangeForm } from "./CashForm";
import {
  type Group as ChooserGroup,
  groupOf,
  groupsOffered,
  groupTypes,
  pluginNames,
} from "./chooserGroups";
import {
  type ExchangeDraft,
  type ExchangeSide,
  exchangeBatch,
  exchangeField,
  exchangeFields,
  exchangePatches,
  exchangeSides,
  isExchange,
  otherCurrency,
  readExchangeAmount,
  sameCurrency,
} from "./exchange";
import type { Place, SidesState } from "./FormDetails";
import {
  InstrumentSheet,
  title as instrumentTitle,
  PickerBody,
} from "./InstrumentPicker";
import { TradeForm } from "./TradeForm";
import { tradeFigures } from "./tradeFigures";
import {
  clearedAmounts,
  initialTradeState,
  type TradeSale,
  type TradeState,
} from "./tradeState";
import {
  errorFields,
  formSpec,
  idempotencyHeaders,
  transactionRequest,
} from "./transactionKind";
import { type Type, typeIconNames, typeName } from "./transactionTypes";
import { UnitsForm } from "./UnitsForm";

/** Whether tx is a row of a transfer. */
const isTransfer = (tx: Transaction) =>
  tx.type === "transferIn" || tx.type === "transferOut";

/** Whether tx is a row of a transfer of units, which moves no cash. */
const isUnitTransfer = (tx: Transaction) => isTransfer(tx) && !!tx.instrumentId;

/** Whether amount, a decimal string, is above zero, compared as text. */
const positiveDecimal = (amount: string) =>
  !amount.startsWith("-") && /[1-9]/.test(amount);

/**
 * The quantity of each instrument the account accountId holds today, by instrument id, for those it holds more than
 * zero of, from its holdings, once enabled. Under "holdings", so every write refreshes it.
 */
function useHeld(accountId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["holdings", "held", accountId],
    enabled,
    queryFn: async () => {
      const holdings = await api<Holdings>(
        "GET",
        `/api/v1/holdings?accountId=${encodeURIComponent(accountId)}`,
      );
      return Object.fromEntries(
        holdings.items.map((h) => [h.instrument.id, h.quantity]),
      ) as Record<string, string>;
    },
  });
}

/** The cash of an account in a portfolio ("" for none) by currency, once enabled, under "holdings". */
function useCash(accountId: string, portfolioId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["holdings", "cash", accountId, portfolioId],
    enabled,
    queryFn: async () => {
      const res = await api<List<Cash>>(
        "GET",
        `/api/v1/cash?accountId=${encodeURIComponent(accountId)}&portfolioId=${encodeURIComponent(portfolioId || "none")}`,
      );
      return res.items;
    },
  });
}

/**
 * A guard's refusal short in plain words, naming its account, portfolio and instrument among accounts, portfolios and
 * instruments: cash short by an amount, or a position short by a quantity, in the user's locale.
 */
export const shortfallLine = (
  short: Shortfall,
  accounts: Account[],
  portfolios: Portfolio[],
  instruments: Instrument[],
  locale: string | undefined,
) => {
  const params = {
    date: formatDate(short.date, locale),
    account: accounts.find((a) => a.id === short.accountId)?.name ?? "",
    portfolio: portfolios.find((p) => p.id === short.portfolioId)?.name ?? "",
  };
  if (short.amount)
    return t(
      short.portfolioId ? "transaction.short" : "transaction.short.noPortfolio",
      { ...params, amount: formatMoney(short.amount, locale) },
    );
  return t(
    short.portfolioId
      ? "transaction.shortUnits"
      : "transaction.shortUnits.noPortfolio",
    {
      ...params,
      quantity: formatQuantity(short.quantity ?? "", locale),
      symbol:
        instruments.find((i) => i.id === short.instrumentId)?.symbol ?? "",
    },
  );
};

/**
 * The chooser's key for a plugin's entry e.
 */
const entryKey = (e: TransactionEntry) =>
  `entry:${e.pluginId}:${e.entry}` as const;
type EntryKey = ReturnType<typeof entryKey>;

/** The type an edit of tx starts from: an exchange, its two-row kind, or its row's type. */
const initialType = (tx: Transaction): Type | EntryKey =>
  isExchange(tx)
    ? "exchange"
    : isUnitTransfer(tx)
      ? "units"
      : isTransfer(tx)
        ? "transfer"
        : (tx.type as Type);

/**
 * What happened, as the sheet's first page: the groups offered, or the types of the group whose page is shown, each a
 * name and one line about it. An edit offers only the types it can become; a transfer's rows offer none of it at all.
 */
function TypeChooser({
  transaction: tx,
  entries,
  group,
  onGroup,
  onChoose,
}: {
  transaction?: Transaction;
  entries: TransactionEntry[];
  group: ChooserGroup | null;
  onGroup: (g: ChooserGroup) => void;
  onChoose: (type: Type | EntryKey) => void;
}) {
  const editing = !!tx;
  const row = (
    key: string,
    name: string,
    detail: string,
    icon: IconName,
    onPress: () => void,
  ): Choice => ({
    id: key,
    title: name,
    detail,
    described: true,
    label: name,
    avatar: <Tile icon={icon} />,
    onPress,
  });
  if (group === null) {
    const details: Record<"cash" | "investments", string> = {
      cash: editing
        ? t("transaction.group.cash.aboutEdit")
        : t("transaction.group.cash.about"),
      investments: editing
        ? t("transaction.group.investments.aboutEdit")
        : t("transaction.group.investments.about"),
    };
    const icons: Record<"cash" | "investments", IconName> = {
      cash: "hand",
      investments: "pie",
    };
    const groups = groupsOffered(editing, entries.length).map((g) =>
      row(
        g,
        t(`transaction.group.${g}`),
        g === "plugins"
          ? pluginNames(entries.map((e) => e.plugin))
          : details[g],
        g === "plugins" ? "puzzle" : icons[g],
        () => onGroup(g),
      ),
    );
    return <ChoiceList choices={groups} />;
  }
  const plugins: Choice[] = entries.map((e) =>
    row(entryKey(e), e.label, e.plugin, "entry", () => onChoose(entryKey(e))),
  );
  const choices =
    group === "plugins"
      ? plugins
      : groupTypes(group, editing).map((k) =>
          row(
            k,
            typeName(k),
            k === "exchange"
              ? t("exchange.about")
              : t(`transaction.about.${k}`),
            // Units move from one account to another as cash does.
            k === "transfer" || k === "units"
              ? "transfer"
              : (typeIconNames[k] ?? "entry"),
            () => onChoose(k),
          ),
        );
  return <ChoiceList choices={choices} />;
}

/** The action button's label for each type of a create. */
const addLabels: Record<Type, MessageKey> = {
  deposit: "form.addDeposit",
  withdrawal: "form.addWithdrawal",
  fee: "form.addFee",
  income: "form.addIncome",
  buy: "form.addBuy",
  sell: "form.addSale",
  transfer: "form.addTransfer",
  units: "form.addTransfer",
  exchange: "exchange.add",
};

/** The message each of the exchange form's fields shows for a refused write. */
const exchangeFieldMessages: Record<string, MessageKey> = {
  "amount.amount": "field.amount.positive",
  "amount.currency": "field.currency.invalid",
  "got.amount": "field.amount.positive",
  "got.currency": "field.currency.invalid",
  fee: "field.amount.positive",
  date: "field.date.invalid",
  accountId: "field.account.gone",
  toAccountId: "field.account.gone",
  portfolioId: "field.portfolio.gone",
};

/** The exchange form's first state: an exchange row's two sides, or an empty create in account. */
function initialExchange(
  tx: Transaction | undefined,
  account: Account,
  locale: string,
): ExchangeDraft {
  if (tx) {
    const sides = exchangeSides(tx);
    if (sides && isExchange(tx))
      return {
        paid: decimalText(sides.out.amount.amount, locale),
        paidCurrency: sides.out.amount.currency,
        got: decimalText(sides.in.amount.amount, locale),
        gotCurrency: sides.in.amount.currency,
        fee: "",
        fromAccountId: sides.out.accountId,
        toAccountId: sides.in.accountId,
      };
  }
  return {
    paid: "",
    paidCurrency: account.currency,
    got: "",
    gotCurrency: otherCurrency(account.currency),
    fee: "",
    fromAccountId: account.id,
    toAccountId: account.id,
  };
}

/**
 * Each side's place as a transfer or a transfer of units starts: the screen's account and portfolio for a create (the
 * other account after the first, with no portfolio), or the edited row's side and its counterpart's.
 */
function startSides(
  tx: Transaction | undefined,
  account: Account,
  portfolioId: string | undefined,
  accounts: Account[],
): SidesState {
  const own = tx?.type === "transferIn" ? "to" : "from";
  const side = (name: "from" | "to"): Place => {
    const at =
      !tx || !isTransfer(tx)
        ? name === "from"
          ? { accountId: account.id, portfolioId: portfolioId ?? "" }
          : {
              accountId:
                accounts.find((a) => a.id !== account.id)?.id ?? account.id,
              portfolioId: "",
            }
        : name === own
          ? tx
          : tx.counterpart;
    return {
      accountId: at?.accountId ?? account.id,
      portfolioId: at?.portfolioId ?? "",
    };
  };
  return { from: side("from"), to: side("to") };
}

/**
 * The sheet that records a transaction or a transfer into (or, for a transfer, from) account and portfolioId (none
 * unless given), which it preselects with the account's currency, or edits transaction when given, prefilled with it.
 * It opens on what happened, or on an edit's form, and shows a type's form once it is chosen. Only once open, it loads
 * what it offers to choose from (the user's accounts with their brokerages, their portfolios and the instruments) and
 * the user's time zone, whose today is the latest date it allows, and shows nothing until it has them.
 */
export function TransactionSheet({
  open,
  onClose,
  account,
  portfolioId,
  transaction,
  sale,
}: {
  open: boolean;
  onClose: () => void;
  account: Account;
  portfolioId?: string;
  transaction?: Transaction;
  sale?: TradeSale;
}) {
  const accounts = useQuery({ ...accountsQuery, enabled: open }).data?.items;
  const brokerages = useQuery({ ...brokeragesQuery, enabled: open }).data
    ?.items;
  const portfolios = useQuery({ ...portfoliosQuery, enabled: open }).data
    ?.items;
  const instruments = useQuery({ ...instrumentsQuery, enabled: open }).data
    ?.items;
  const me = useQuery({ ...meQuery, enabled: open }).data;
  // The plugins' entries, which a new transaction offers once they are loaded; the core's types do not wait for them.
  const entries = useQuery({ ...pluginUIQuery, enabled: open && !transaction })
    .data?.transactionEntries;
  if (!accounts || !brokerages || !portfolios || !instruments || !me?.timeZone)
    return null;
  return (
    <TransactionSheetBody
      open={open}
      onClose={onClose}
      account={account}
      portfolioId={portfolioId}
      transaction={transaction}
      sale={sale}
      accounts={accounts}
      brokerages={brokerages}
      portfolios={portfolios}
      instruments={instruments}
      today={todayIn(me.timeZone)}
      locale={me.locale}
      entries={entries ?? []}
    />
  );
}

/** The sheet's pages, with what the user typed kept above them so that it survives Back and picking again. */
function TransactionSheetBody({
  open,
  onClose,
  account,
  portfolioId,
  transaction: tx,
  sale,
  accounts,
  brokerages,
  portfolios,
  instruments,
  today,
  locale,
  entries,
}: {
  open: boolean;
  onClose: () => void;
  account: Account;
  portfolioId?: string;
  transaction?: Transaction;
  sale?: TradeSale;
  accounts: Account[];
  brokerages: Brokerage[];
  portfolios: Portfolio[];
  instruments: Instrument[];
  today: string;
  locale: string;
  entries: TransactionEntry[];
}) {
  const editing = !!tx;
  const startType = editing && tx ? initialType(tx) : sale ? "sell" : null;
  const valuedFor = (id: string | null | undefined) =>
    !!instruments.find((i) => i.id === id)?.valuedByPlugin;
  const [type, setType] = useState<Type | EntryKey | null>(startType);
  const [page, setPage] = useState<"type" | "pick" | "form">(
    editing || sale ? "form" : "type",
  );
  // Which group's page the chooser shows; null is the groups themselves.
  const [group, setGroup] = useState<ChooserGroup | null>(
    editing && startType ? groupOf(startType) : null,
  );
  const [instrumentId, setInstrumentId] = useState(
    tx?.instrumentId ?? sale?.instrumentId ?? "",
  );
  const [editList, setEditList] = useState(false);
  const newTrade = () =>
    initialTradeState({
      transaction: tx,
      type: startType,
      account,
      portfolioId,
      locale,
      valued: valuedFor(tx?.instrumentId ?? sale?.instrumentId),
      sale,
    });
  const [trade, setTrade] = useState<TradeState>(newTrade);
  const [sides, setSides] = useState<SidesState>(() =>
    startSides(tx, account, portfolioId, accounts),
  );
  // Each opening starts again, on the chooser of a create or the form of an edit.
  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (open) {
      setType(startType);
      setPage(editing || sale ? "form" : "type");
      setGroup(editing && startType ? groupOf(startType) : null);
      setInstrumentId(tx?.instrumentId ?? sale?.instrumentId ?? "");
      setEditList(false);
      setTrade(newTrade());
      setSides(startSides(tx, account, portfolioId, accounts));
    }
  }

  const offered = editing ? [] : entries;
  const heldAccount =
    type === "sell"
      ? trade.place.accountId
      : type === "units"
        ? sides.from.accountId
        : account.id;
  const pickHeldQuery = useHeld(
    heldAccount,
    open && page === "pick" && (type === "sell" || type === "units"),
  );
  const pickHeld = pickHeldQuery.data ?? {};
  const chosenInstrument = instruments.find((i) => i.id === instrumentId);
  const chosenEntry = offered.find((e) => entryKey(e) === type);

  const chooseInstrument = (id: string) => {
    if (id !== "" && id !== instrumentId)
      setTrade((prev) => clearedAmounts(prev));
    setInstrumentId(id);
  };

  const chooseType = (k: Type | EntryKey) => {
    const changed = k !== type;
    setType(k);
    if (!editing && changed) {
      setInstrumentId("");
      setTrade((prev) => ({ ...clearedAmounts(prev), cashOn: false }));
      setSides(startSides(tx, account, portfolioId, accounts));
    }
    if (editing) {
      // Only the switch resets: on when the new type is the row's own and it was stored as cash, else off.
      const cashOn = k === tx?.type && tx?.settlement === "cash";
      setTrade((prev) => (prev.cashOn === cashOn ? prev : { ...prev, cashOn }));
    }
    if (!editing && (k === "buy" || k === "sell" || k === "units")) {
      setEditList(false);
      setPage("pick");
      return;
    }
    setPage("form");
  };

  let title: string;
  if (editing) title = t("transaction.edit");
  else if (page === "type")
    title =
      group !== null ? t(`transaction.group.${group}`) : t("transaction.add");
  else if (page === "pick")
    title = editList
      ? t("picker.title.edit")
      : type
        ? typeName(type)
        : t("transaction.add");
  else if (chosenEntry) title = chosenEntry.label;
  else if (type === "buy" || type === "sell")
    title = chosenInstrument
      ? `${typeName(type)} ${chosenInstrument.symbol}`
      : typeName(type);
  else title = type ? typeName(type) : t("transaction.add");

  let onBack: (() => void) | undefined;
  if (page === "type") {
    if (group !== null) onBack = () => setGroup(null);
    else if (editing) onBack = () => setPage("form");
  } else if (!editing) {
    if (page === "form")
      onBack = () => {
        if (type === "buy" || type === "sell" || type === "units") {
          setEditList(false);
          setPage("pick");
        } else setPage("type");
      };
    else if (page === "pick")
      onBack = () => {
        setEditList(false);
        setPage("type");
      };
  }

  const action =
    !editing && page === "pick" ? (
      <Button variant="text" onPress={() => setEditList(!editList)}>
        {editList ? t("picker.done") : t("picker.edit")}
      </Button>
    ) : undefined;

  return (
    <Sheet
      // The dialog keeps one name while the visible title changes: an add or an edit, on every page.
      label={editing ? t("transaction.edit") : t("transaction.add")}
      title={title}
      open={open}
      onClose={onClose}
      onBack={onBack}
      action={action}
    >
      <SheetPage key={page === "type" ? `type:${group ?? ""}` : page}>
        {page === "type" || !type ? (
          <TypeChooser
            transaction={tx}
            entries={offered}
            group={group}
            onGroup={setGroup}
            onChoose={chooseType}
          />
        ) : page === "pick" &&
          (type === "buy" || type === "sell" || type === "units") ? (
          <PickerBody
            instruments={instruments}
            value={instrumentId}
            onChoose={(id) => {
              chooseInstrument(id);
              if (id !== "") {
                setEditList(false);
                setPage("form");
              }
            }}
            held={type === "buy" ? undefined : pickHeld}
            market={type === "buy"}
            locale={locale}
            edit={editList}
          />
        ) : (
          <TransactionForm
            type={type}
            onChangeType={() => setPage("type")}
            transaction={tx}
            account={account}
            portfolioId={portfolioId}
            accounts={accounts}
            brokerages={brokerages}
            portfolios={portfolios}
            today={today}
            locale={locale}
            entries={offered}
            instrumentId={instrumentId}
            onInstrumentChange={chooseInstrument}
            trade={trade}
            setTrade={setTrade}
            sides={sides}
            setSides={setSides}
            onSaved={onClose}
          />
        )}
      </SheetPage>
    </Sheet>
  );
}

function TransactionForm({
  type,
  onChangeType,
  transaction: tx,
  account,
  portfolioId,
  accounts,
  brokerages,
  portfolios,
  today,
  locale,
  entries,
  instrumentId,
  onInstrumentChange,
  trade,
  setTrade,
  sides,
  setSides,
  onSaved,
}: {
  type: Type | EntryKey;
  /** Called when the user asks to change the type: it goes back to the chooser. */
  onChangeType: () => void;
  transaction?: Transaction;
  account: Account;
  portfolioId?: string;
  accounts: Account[];
  brokerages: Brokerage[];
  portfolios: Portfolio[];
  today: string;
  // The user's, which held quantities, shortfalls and the trade's amount are in.
  locale: string;
  // The plugins' entries, offered beside the core's types: each opens its plugin's flow in place of the form.
  entries: TransactionEntry[];
  instrumentId: string;
  onInstrumentChange: (id: string) => void;
  trade: TradeState;
  setTrade: Dispatch<SetStateAction<TradeState>>;
  sides: SidesState;
  setSides: Dispatch<SetStateAction<SidesState>>;
  onSaved: () => void;
}) {
  // One key per opened form, so that a double submit or a retry records one transaction.
  const [key] = useState(newKey);
  // The edit's Instrument row opens the picker sheet over the mounted form.
  const [instrumentSheetOpen, setInstrumentSheetOpen] = useState(false);
  const isExchangeForm = type === "exchange";
  const [exchangeDraft, setExchangeDraft] = useState<ExchangeDraft>(() =>
    initialExchange(tx, account, locale),
  );
  const onExchangeChange = (patch: Partial<ExchangeDraft>) => {
    setExchangeDraft((prev) => {
      const next = { ...prev, ...patch };
      // The To account follows the From account while both were the same.
      if (
        patch.fromAccountId !== undefined &&
        prev.toAccountId === prev.fromAccountId
      )
        next.toAccountId = patch.fromAccountId;
      return next;
    });
  };
  const entry = entries.find((e) => entryKey(e) === type);
  const instruments = useQuery(instrumentsQuery);
  const known = instruments.data?.items ?? [];
  const chosen = known.find((i) => i.id === instrumentId);
  const valued = !!chosen?.valuedByPlugin;
  const currency = chosen?.currency ?? "";
  const minor = currencies[currency] ?? 2;
  // Units of an instrument its plugin values, such as a bond, whose price need be no unit's, carry the amount typed:
  // what was paid, received, or what the units are worth. An edit of the row's own instrument starts
  // from the row's amount; another instrument starts empty, as its amount is another.
  const spec = formSpec(type, tx, chosen);
  const heldQuery = useHeld(
    spec.trade ? trade.place.accountId : sides.from.accountId,
    spec.moves,
  );
  const held = heldQuery.data ?? {}; // until it answers, the instruments are not yet sorted: the picker waits
  const buyCash = useCash(
    trade.place.accountId,
    trade.place.portfolioId,
    spec.trade && type === "buy",
  );
  // The cash in the paid currency in the From account of an exchange.
  const exchangeCash = useCash(
    exchangeDraft.fromAccountId,
    trade.place.portfolioId,
    isExchangeForm && !tx,
  );
  // The side of a transfer that an edit changes: its own row's.
  const own = tx?.type === "transferIn" ? "to" : "from";
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: async (f: FormData) => {
      if (isExchangeForm) {
        if (tx) {
          const sides = exchangeSides(tx);
          if (!sides) return;
          const patches = exchangePatches(
            { date: tx.date, out: sides.out, in: sides.in },
            {
              date: trade.date || tx.date,
              out: {
                accountId: exchangeDraft.fromAccountId,
                amount: {
                  amount: readExchangeAmount(exchangeDraft.paid, locale),
                  currency: exchangeDraft.paidCurrency,
                },
              },
              in: {
                accountId: exchangeDraft.toAccountId,
                amount: {
                  amount: readExchangeAmount(exchangeDraft.got, locale),
                  currency: exchangeDraft.gotCurrency,
                },
              },
            },
          );
          for (const patch of patches) {
            try {
              await api(patch.method, patch.path, patch.body);
            } catch (e) {
              if (e instanceof ApiError)
                (e as ApiError & { exchangeSide?: ExchangeSide }).exchangeSide =
                  patch.side;
              throw e;
            }
          }
          return;
        }
        const body = exchangeBatch(
          exchangeDraft,
          trade.place.portfolioId,
          trade.date || today,
          locale,
        );
        const method = "POST";
        await api(
          method,
          "/api/v1/transactions/batch",
          body,
          idempotencyHeaders(method, key),
        );
        return;
      }
      // Only a core type has the form: an entry's flow is its plugin's.
      const { method, path, body } = transactionRequest(
        type as Type,
        f,
        locale,
        tx,
        spec.valued,
      );
      await api(method, path, body, idempotencyHeaders(method, key));
    },
    onSuccess: async () => {
      await refetchLedger(queryClient);
      onSaved();
    },
  });
  const err = save.error;
  const short = err instanceof ApiError ? err.shortfall : null;
  // A transfer's sides: one is refused when they are the same place, named "to" on a create and by the edited row.
  const sameSides =
    spec.twoRows &&
    err instanceof ApiError &&
    err.code === "validation_failed" &&
    !!(err.fields?.to || err.fields?.accountId);
  const errorOnAccount = sameSides ? (tx ? own : "to") : undefined;
  const placeGone =
    spec.twoRows &&
    err instanceof ApiError &&
    err.code === "not_found" &&
    !err.fields?.instrumentId;
  const errors = formErrors(err, errorFields(spec, sameSides));
  const errorSide =
    err instanceof ApiError
      ? (err as ApiError & { exchangeSide?: ExchangeSide }).exchangeSide
      : undefined;
  const exchangeShortfall =
    err instanceof ApiError &&
    (err.code === "insufficient_cash" || !!err.shortfall);
  const exchangeRefusals = exchangeFields(
    err instanceof ApiError ? err.fields : null,
    errorSide ?? "out",
  );
  const fieldError = (name: string) => {
    if (!isExchangeForm) return errors.field(name);
    if (exchangeShortfall)
      return name === "amount.amount" && short
        ? shortfallLine(short, accounts, portfolios, known, locale)
        : undefined;
    const message = exchangeFieldMessages[name];
    return message && name in exchangeRefusals ? t(message) : undefined;
  };
  const read = (typedText: string) =>
    typedText.trim() === "" ? "" : readDecimal(typedText, locale);
  const stored =
    tx && chosen && tx.type === type && tx.instrumentId === chosen.id
      ? {
          quantity: tx.quantity ?? "",
          price: tx.price ?? "",
          fees: tx.fees ?? "",
          amount: tx.amount.amount,
        }
      : undefined;
  const figures = tradeFigures({
    sell: type === "sell",
    mode: trade.mode,
    quantity: read(trade.quantity),
    big: read(trade.big),
    fees: read(trade.fees),
    minor,
    stored,
  });
  const feesTooHigh = spec.trade && !valued && figures.feesTooHigh;
  const quantityZero = spec.trade && figures.quantityZero;
  const cashItem =
    spec.trade && type === "buy" && chosen
      ? buyCash.data?.find(
          (c) =>
            c.accountId === trade.place.accountId &&
            c.amount.currency === chosen.currency,
        )
      : undefined;
  const cashAvailable =
    cashItem && positiveDecimal(cashItem.amount.amount)
      ? cashItem.amount.amount
      : undefined;
  const cashLoading = spec.trade && type === "buy" && buyCash.isLoading;
  const exchangeSame = sameCurrency(
    exchangeDraft.paidCurrency,
    exchangeDraft.gotCurrency,
  );
  const exchangeCashItem = exchangeCash.data?.find(
    (c) =>
      c.accountId === exchangeDraft.fromAccountId &&
      c.amount.currency === exchangeDraft.paidCurrency,
  );
  const exchangeAvailable =
    exchangeCashItem && positiveDecimal(exchangeCashItem.amount.amount)
      ? exchangeCashItem.amount.amount
      : undefined;
  const exchangeBlocked =
    isExchangeForm && (exchangeSame || (!tx && exchangeCash.isLoading));
  const exchangeForm: ExchangeForm | undefined = isExchangeForm
    ? {
        draft: exchangeDraft,
        onChange: onExchangeChange,
        available: exchangeAvailable,
        sameCurrency: exchangeSame,
        editing: !!tx,
      }
    : undefined;
  const blocked =
    (spec.moves && !instrumentId) ||
    (spec.trade &&
      (quantityZero || feesTooHigh || (trade.cashOn && cashLoading))) ||
    exchangeBlocked;
  const alert = isExchangeForm
    ? exchangeShortfall
      ? undefined
      : err instanceof ApiError &&
          err.fields &&
          Object.keys(err.fields).length > 0 &&
          Object.keys(err.fields).every((path) =>
            exchangeField(path, errorSide ?? "out"),
          )
        ? undefined
        : err
          ? formError(err)
          : undefined
    : short
      ? shortfallLine(short, accounts, portfolios, known, locale)
      : placeGone
        ? t("transfer.placeGone")
        : errors.alert;
  if (entry)
    return (
      // The plugin's flow, in its frame, opened from this account (and portfolio), its defaults.
      <PluginFrame
        key={type}
        pluginId={entry.pluginId}
        plugin={entry.plugin}
        view={entry.view}
        params={{
          accountId: account.id,
          ...(portfolioId ? { portfolioId } : {}),
        }}
        onClose={onSaved}
      />
    );
  return (
    <>
      <Form error={err} onSubmit={(f) => save.mutate(f)}>
        {/* An edit changes its type from its form's first row; a transfer's rows stay a transfer of the same kind. */}
        {tx && (
          <Group>
            {isTransfer(tx) ? (
              <GroupRow label={t("field.type")} value={typeName(type)} />
            ) : (
              <GroupRow
                label={t("field.type")}
                value={typeName(type)}
                onPress={onChangeType}
              />
            )}
            {spec.moves && (
              <GroupRow
                label={t("field.instrument")}
                value={
                  chosen
                    ? instrumentTitle(chosen)
                    : t("field.instrument.choose")
                }
                onPress={() => setInstrumentSheetOpen(true)}
                error={fieldError("instrumentId")}
              />
            )}
          </Group>
        )}
        {spec.moves && <HiddenField name="instrumentId" value={instrumentId} />}
        {spec.trade ? (
          <TradeForm
            type={type as "buy" | "sell"}
            transaction={tx}
            chosen={chosen}
            accounts={accounts}
            brokerages={brokerages}
            portfolios={portfolios}
            today={today}
            locale={locale}
            trade={trade}
            setTrade={setTrade}
            figures={figures}
            feesTooHigh={feesTooHigh}
            errors={fieldError}
            cashAvailable={cashAvailable}
            cashLoading={cashLoading}
            held={held}
          />
        ) : spec.moves ? (
          <UnitsForm
            transaction={tx}
            chosen={chosen}
            accounts={accounts}
            brokerages={brokerages}
            portfolios={portfolios}
            today={today}
            locale={locale}
            trade={trade}
            setTrade={setTrade}
            sides={sides}
            setSides={setSides}
            own={own}
            errors={fieldError}
            errorOnAccount={errorOnAccount}
            held={held}
            priceHint={spec.priceHint}
            valued={spec.valued}
          />
        ) : (
          <CashForm
            type={type as Type}
            transaction={tx}
            account={account}
            accounts={accounts}
            brokerages={brokerages}
            portfolios={portfolios}
            today={today}
            locale={locale}
            trade={trade}
            setTrade={setTrade}
            sides={sides}
            setSides={setSides}
            own={own}
            errors={fieldError}
            errorOnAccount={errorOnAccount}
            exchange={exchangeForm}
          />
        )}
        <FormAlert message={alert} />
        <Submit
          pending={save.isPending}
          needsChange={!!tx && (spec.twoRows || tx.type === type)}
          baseline={instruments.isPending ? null : "settled"}
          blocked={blocked}
        >
          {tx ? t("form.save") : t(addLabels[type as Type])}
        </Submit>
      </Form>
      {tx && spec.moves && instrumentSheetOpen && (
        <InstrumentSheet
          open={instrumentSheetOpen}
          onClose={() => setInstrumentSheetOpen(false)}
          instruments={known}
          value={instrumentId}
          onChoose={onInstrumentChange}
          held={type === "buy" ? undefined : held}
          market={type === "buy"}
          locale={locale}
        />
      )}
    </>
  );
}
