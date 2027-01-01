import {
  Badge,
  Button,
  Card,
  FormAlert,
  Heading,
  Inline,
  List,
  type ListItem,
  SearchField,
  Sheet,
  Skeleton,
  Stack,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { ApiError, api } from "../api";
import type {
  Instrument,
  InstrumentCandidate,
  InstrumentSearch,
} from "../api.gen";
import { formError } from "../formErrors";
import { t } from "../messages";
import { formatDate, formatQuantity } from "../money";
import { instrumentsQuery } from "../queries";
import { held, pickerSections } from "./pickerSections";

const candidateKey = (c: InstrumentCandidate) =>
  `${c.symbol} ${c.exchange} ${c.currency}`;

/** Why a search failed, in plain words: no provider is enabled, every provider failed, or anything else. */
const searchError = (error: Error) =>
  error instanceof ApiError && error.code === "no_provider"
    ? t("equity.noProvider")
    : error instanceof ApiError && error.code === "plugin_failed"
      ? t("equity.failed")
      : formError(error);

/** i's title: its symbol, and its exchange when it has one. */
export const title = (i: Instrument) =>
  i.exchange ? `${i.symbol} · ${i.exchange}` : i.symbol;

/** i's name for a screen reader: its title and currency. */
const instrumentLabel = (i: Instrument) => `${title(i)} · ${i.currency}`;

/** i's second line: its currency, then what the user holds or last did with it; a hidden one in normal mode says so. */
const detail = (i: Instrument, edit: boolean, locale: string) =>
  `${i.currency} · ${
    !edit && i.hidden
      ? t("picker.hiddenLine")
      : held(i)
        ? t("picker.held", { quantity: formatQuantity(i.held ?? "0", locale) })
        : i.lastUsed
          ? t("picker.lastUsed", { date: formatDate(i.lastUsed, locale) })
          : t("picker.never")
  }`;

/** An edit of the user's list: an instrument and what becomes of it. */
type Edit = { kind: "remove" | "hide" | "show"; instrument: Instrument };

/** The last edit, with its Undo when it has one. */
type Status = { text: string; undo?: () => void };

/** The tile in front of an instrument: its symbol's first four characters. */
const symbolTile = (symbol: string) => <Tile text={symbol.slice(0, 4)} />;

/**
 * The picker's search field, the user's instruments, the market's matches and the edit list, with its search,
 * mutations and status line.
 */
export function PickerBody({
  instruments,
  value,
  onChoose,
  held: heldByAccount,
  market: searchMarket = true,
  locale,
  edit,
}: {
  instruments: Instrument[];
  value: string;
  onChoose: (id: string) => void;
  /** Quantities an account holds, by instrument id: those instruments come first, with their quantity. */
  held?: Record<string, string>;
  /** Whether typing also searches the market; without it, the search only narrows the user's list. */
  market?: boolean;
  locale: string;
  edit: boolean;
}) {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<Status | null>(null);
  const [refusals, setRefusals] = useState<Record<string, string>>({});
  // Edit list and Done clear only what the last edit said; the search box keeps what was typed.
  const [shownEdit, setShownEdit] = useState(edit);
  if (shownEdit !== edit) {
    setShownEdit(edit);
    setStatus(null);
    setRefusals({});
  }
  // The search box as typed, and as it stands 800 ms after the last keystroke, so that a provider's limits are not
  // spent on every key.
  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(query), 800);
    return () => clearTimeout(timer);
  }, [query]);

  // The quantity of i an account holds, when there is one.
  const quantityOf = (i: Instrument) => heldByAccount?.[i.id];

  const { yours, hidden } = pickerSections(
    instruments,
    heldByAccount,
    query,
    edit,
  );
  const hiddenAll = instruments.filter((i) => i.hidden);
  const q = query.trim();
  const marketSearch = searchMarket && !edit && q.length >= 2;
  const search = debounced.trim();
  const found = useQuery({
    queryKey: ["instrument-search", search],
    queryFn: () =>
      api<InstrumentSearch>(
        "GET",
        `/api/v1/instruments/search?q=${encodeURIComponent(search)}`,
      ),
    enabled: marketSearch && search.length >= 2,
    retry: false,
  });

  const add = useMutation({
    mutationFn: (c: InstrumentCandidate) =>
      api<Instrument>("POST", "/api/v1/instruments", c),
    onSuccess: async (i) => {
      await queryClient.invalidateQueries({
        queryKey: instrumentsQuery.queryKey,
      });
      onChoose(i.id);
    },
  });
  // Choosing a hidden instrument first shows it again.
  const unhide = useMutation({
    mutationFn: (i: Instrument) =>
      api("DELETE", `/api/v1/instruments/${i.id}/hidden`),
    onSuccess: async (_r, i) => {
      await queryClient.invalidateQueries({
        queryKey: instrumentsQuery.queryKey,
      });
      onChoose(i.id);
    },
  });
  const undo = useMutation({
    mutationFn: async (u: { kind: "add" | "show"; instrument: Instrument }) => {
      if (u.kind === "add")
        await api("POST", "/api/v1/instruments", {
          symbol: u.instrument.symbol,
          exchange: u.instrument.exchange,
          currency: u.instrument.currency,
          name: u.instrument.name,
        });
      else await api("DELETE", `/api/v1/instruments/${u.instrument.id}/hidden`);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: instrumentsQuery.queryKey,
      });
      setStatus(null);
      setRefusals({});
    },
  });
  const change = useMutation({
    mutationFn: async (e: Edit): Promise<Status> => {
      const i = e.instrument;
      if (e.kind === "remove") {
        await api("DELETE", `/api/v1/instruments/${i.id}`);
        return {
          text: t("picker.removed", { symbol: i.symbol }),
          undo: () => undo.mutate({ kind: "add", instrument: i }),
        };
      }
      if (e.kind === "hide") {
        await api("PUT", `/api/v1/instruments/${i.id}/hidden`);
        return {
          text: t("picker.hid", { symbol: i.symbol }),
          undo: () => undo.mutate({ kind: "show", instrument: i }),
        };
      }
      await api("DELETE", `/api/v1/instruments/${i.id}/hidden`);
      return { text: t("picker.shown", { symbol: i.symbol }) };
    },
    onSuccess: async (s, e) => {
      await queryClient.invalidateQueries({
        queryKey: instrumentsQuery.queryKey,
      });
      setStatus(s);
      if (
        (e.kind === "remove" || e.kind === "hide") &&
        e.instrument.id === value
      )
        onChoose("");
    },
    onError: (error, e) => {
      // The server says why it refuses, such as that units are still held.
      if (error instanceof ApiError && error.code === "conflict")
        setRefusals((r) => ({ ...r, [e.instrument.id]: error.message }));
    },
  });

  /**
   * One instrument in the picker: tapping it chooses it, or in edit mode its action edits the list. It shows its
   * tile, its title, its currency and state, its name, the Held badge, the quantity held, and a chevron.
   */
  const instrumentItem = (i: Instrument): ListItem => {
    const quantity = quantityOf(i);
    const row = {
      id: i.id,
      avatar: symbolTile(i.symbol),
      title: title(i),
      detail: detail(i, edit, locale),
      note: i.name,
    };
    if (edit) {
      const kind = i.hidden ? "show" : i.lastUsed ? "hide" : "remove";
      return {
        ...row,
        action: {
          label: t(
            kind === "show"
              ? "picker.show"
              : kind === "hide"
                ? "picker.hide"
                : "picker.remove",
          ),
          accessibleLabel: t(
            kind === "show"
              ? "picker.show.label"
              : kind === "hide"
                ? "picker.hide.label"
                : "picker.remove.label",
            { instrument: instrumentLabel(i) },
          ),
          onPress: () => change.mutate({ kind, instrument: i }),
          disabled: change.isPending,
        },
        error: refusals[i.id],
      };
    }
    return {
      ...row,
      label: t("picker.choose.label", { instrument: instrumentLabel(i) }),
      badge: held(i) ? <Badge>{t("picker.badge.held")}</Badge> : undefined,
      value:
        quantity !== undefined
          ? t("picker.heldShort", {
              quantity: formatQuantity(quantity, locale),
            })
          : undefined,
      onPress: () => (i.hidden ? unhide.mutate(i) : onChoose(i.id)),
      disabled: i.hidden && unhide.isPending,
    };
  };

  // The market's candidates that are not among the user's instruments already.
  const candidates = (found.data?.items ?? []).filter(
    (c) =>
      !instruments.some(
        (i) =>
          i.symbol === c.symbol &&
          (i.exchange ?? "") === c.exchange &&
          i.currency === c.currency,
      ),
  );
  const candidateItem = (c: InstrumentCandidate): ListItem => ({
    id: candidateKey(c),
    label: t("picker.add.label", {
      symbol: c.symbol,
      exchange: c.exchange,
      currency: c.currency,
    }),
    avatar: symbolTile(c.symbol),
    title: `${c.symbol} · ${c.exchange}`,
    detail: c.currency,
    note: c.name,
    badge: <Badge>{t("picker.badge.new")}</Badge>,
    onPress: () => add.mutate(c),
    disabled: add.isPending,
  });

  /** A group of the picker: its heading, then its rows in a card, or its line when it has none. */
  const group = (heading: string, items: ListItem[], line?: string) => (
    <Stack gap="sm">
      <Heading level={3} variant="label" tone="muted">
        {heading}
      </Heading>
      {items.length > 0 ? (
        <Card>
          <List items={items} />
        </Card>
      ) : line !== undefined ? (
        <Text variant="label" tone="muted">
          {line}
        </Text>
      ) : null}
    </Stack>
  );

  return (
    <Stack gap="md">
      <SearchField
        label={t("picker.search")}
        placeholder={
          searchMarket ? t("picker.search") : t("picker.placeholder")
        }
        maxLength={100}
        value={query}
        onChange={setQuery}
      />
      {edit && (
        <Text variant="label" tone="muted">
          {t("picker.edit.hint")}
        </Text>
      )}
      {group(
        q ? t("picker.yours.matching") : t("picker.yours"),
        yours.map(instrumentItem),
        q ? t("picker.noneMatch", { query: q }) : t("picker.empty"),
      )}
      {edit
        ? hiddenAll.length > 0 &&
          group(t("picker.hidden"), hiddenAll.map(instrumentItem))
        : hidden.length > 0
          ? group(t("picker.hidden"), hidden.map(instrumentItem))
          : !q && hiddenAll.length > 0
            ? group(
                t("picker.hidden"),
                [],
                t("picker.hiddenCount", {
                  count: String(hiddenAll.length),
                }),
              )
            : null}
      {marketSearch && (
        <Stack gap="sm">
          <Heading level={3} variant="label" tone="muted">
            {t("picker.market")}
          </Heading>
          {found.isPending && (
            <Skeleton label={t("picker.searching")} lines={2} />
          )}
          {found.error && <FormAlert message={searchError(found.error)} />}
          {found.data && (
            <>
              <Card>
                <List items={candidates.map(candidateItem)} />
              </Card>
              <Text variant="label" tone="muted">
                {found.data.provider
                  ? t("equity.found", {
                      provider: found.data.provider.name,
                    })
                  : t("equity.none")}
              </Text>
            </>
          )}
          {add.error && <FormAlert message={formError(add.error)} />}
        </Stack>
      )}
      <Inline gap="sm">
        <Text role="status" variant="label" tone="muted">
          {status?.text}
        </Text>
        {status?.undo && (
          <Button variant="secondary" onPress={status.undo}>
            {t("picker.undo")}
          </Button>
        )}
      </Inline>
    </Stack>
  );
}

/**
 * The picker as a sheet: the user's instruments and the market's matches, and in edit mode removes an instrument
 * never traded, hides one sold, or shows a hidden one again. It is a sheet of its own, over a mounted form.
 */
export function InstrumentSheet({
  open,
  onClose,
  instruments,
  value,
  onChoose,
  held: heldByAccount,
  market: searchMarket = true,
  locale,
}: {
  open: boolean;
  onClose: () => void;
  instruments: Instrument[];
  value: string;
  onChoose: (id: string) => void;
  /** Quantities an account holds, by instrument id: those instruments come first, with their quantity. */
  held?: Record<string, string>;
  /** Whether typing also searches the market; without it, the search only narrows the user's list. */
  market?: boolean;
  locale: string;
}) {
  const [edit, setEdit] = useState(false);
  return createPortal(
    <Sheet
      title={edit ? t("picker.title.edit") : t("picker.title")}
      open={open}
      onClose={onClose}
      action={
        <Button variant="text" onPress={() => setEdit(!edit)}>
          {edit ? t("picker.done") : t("picker.edit")}
        </Button>
      }
    >
      <PickerBody
        instruments={instruments}
        value={value}
        onChoose={(id) => {
          onChoose(id);
          if (id !== "") onClose();
        }}
        held={heldByAccount}
        market={searchMarket}
        locale={locale}
        edit={edit}
      />
    </Sheet>,
    document.body,
  );
}
