import {
  Badge,
  Button,
  DateField,
  Form,
  FormAlert,
  Group,
  GroupRow,
  List,
  type ListItem,
  type MenuItem,
  RadioList,
  Section,
  Sheet,
  Stack,
  Submit,
  Text,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { ApiError, api } from "../api";
import type {
  HoldingScreen as HoldingScreenData,
  SplitFraction,
  SplitRow,
  SplitWrite,
} from "../api.gen";
import { ConfirmDelete } from "../ConfirmDelete";
import { formError, formErrors } from "../formErrors";
import { t } from "../messages";
import { todayIn } from "../money";
import { accountsQuery, meQuery, refetchSplits } from "../queries";
import {
  dateRefusal,
  insufficientLine,
  splitDetail,
  splitName,
  topRows,
} from "./splitText";
import { TransactionSheet } from "./TransactionForm";

type SheetKind =
  | "question"
  | "check"
  | "fraction"
  | "add"
  | "edit"
  | "remove"
  | "sale";

type OpenSheet = { kind: SheetKind; splitId: string | null };

type ShortContext = {
  accountName: (accountId: string) => string | undefined;
  symbol: string;
  locale: string | undefined;
};

/** A refusal of a split write: a conflict's own message, an insufficient quantity's split line, or the form's. */
function refusalText(
  err: Error | null,
  short: ShortContext,
): string | undefined {
  if (!err) return undefined;
  if (err instanceof ApiError) {
    if (err.code === "conflict") return err.message;
    if (err.code === "insufficient_quantity" && err.shortfall)
      return insufficientLine(
        err.shortfall,
        short.accountName(err.shortfall.accountId),
        short.symbol,
        short.locale,
      );
  }
  return formError(err);
}

/** The split sheets and the parts of a Holding screen they mount: the check badge, the menu item, the top section,
 * the Splits section and the sheets. */
export function useSplits({
  id,
  d,
}: {
  id: string;
  d: HoldingScreenData | undefined;
}) {
  const [sheet, setSheet] = useState<OpenSheet | null>(null);
  const accounts = useQuery({
    ...accountsQuery,
    enabled: sheet !== null,
  }).data?.items;
  const me = useQuery(meQuery).data;
  const locale = me?.locale;
  const today = me
    ? todayIn(me.timeZone ?? Intl.DateTimeFormat().resolvedOptions().timeZone)
    : "";
  const splits = d?.splits ?? [];
  const fraction = d?.fraction ?? null;
  const short: ShortContext = {
    accountName: (accountId) => accounts?.find((a) => a.id === accountId)?.name,
    symbol: d?.instrument.symbol ?? "",
    locale,
  };
  const close = () => setSheet(null);

  const rows = d ? topRows(d.splits, d.fraction) : [];
  const topItems: ListItem[] = rows.map((row) => ({
    id: row.id,
    title: row.title,
    detail: row.detail,
    wrap: true,
    onPress: () => {
      if (row.fraction) {
        setSheet({ kind: "fraction", splitId: row.splitId });
        return;
      }
      const split = splits.find((s) => s.id === row.splitId);
      if (!split) return;
      setSheet({
        kind: split.check === "asking" ? "question" : "check",
        splitId: row.splitId,
      });
    },
  }));
  const top =
    topItems.length > 0 ? (
      <Section title={t("split.check")}>
        <List items={topItems} />
      </Section>
    ) : null;

  const splitItems: ListItem[] = splits.map((split) => ({
    id: split.id,
    title: split.ratio,
    detail: splitDetail(split),
    badge: split.check !== null ? <Badge>{t("split.check")}</Badge> : undefined,
    wrap: true,
    onPress: () =>
      setSheet({
        kind: split.check === "asking" ? "question" : "edit",
        splitId: split.id,
      }),
  }));
  const section =
    splits.length > 0 ? (
      <Section title={t("split.section")}>
        <List items={splitItems} />
      </Section>
    ) : null;

  const menuItem: MenuItem | undefined =
    d && d.instrument.kind === "equity"
      ? {
          label: t("split.add"),
          onSelect: () => setSheet({ kind: "add", splitId: null }),
        }
      : undefined;

  const split =
    sheet?.splitId !== null && sheet?.splitId !== undefined
      ? splits.find((s) => s.id === sheet.splitId)
      : undefined;
  const account =
    fraction && accounts
      ? accounts.find((a) => a.id === fraction.accountId)
      : undefined;
  let sheets: ReactNode = null;
  if (sheet?.kind === "question" && split)
    sheets = <QuestionSheet split={split} short={short} onClose={close} />;
  else if (sheet?.kind === "check" && split)
    sheets = (
      <CheckSheet
        split={split}
        short={short}
        onClose={close}
        onEdit={() => setSheet({ kind: "edit", splitId: split.id })}
      />
    );
  else if (sheet?.kind === "fraction" && fraction && split)
    sheets = (
      <FractionSheet
        split={split}
        fraction={fraction}
        short={short}
        onClose={close}
        onSale={() => setSheet({ kind: "sale", splitId: fraction.splitId })}
      />
    );
  else if (sheet?.kind === "add")
    sheets = (
      <SplitFormSheet
        id={id}
        isNew
        today={today}
        locale={locale}
        short={short}
        onClose={close}
      />
    );
  else if (sheet?.kind === "edit" && split)
    sheets = (
      <SplitFormSheet
        id={id}
        split={split}
        isNew={false}
        today={today}
        locale={locale}
        short={short}
        onClose={close}
        onRemove={() => setSheet({ kind: "remove", splitId: split.id })}
      />
    );
  else if (sheet?.kind === "remove" && split)
    sheets = <RemoveSheet split={split} onClose={close} />;
  else if (sheet?.kind === "sale" && fraction && account)
    sheets = (
      <TransactionSheet
        open
        onClose={close}
        account={account}
        portfolioId={fraction.portfolioId ?? undefined}
        sale={{
          instrumentId: id,
          quantity: fraction.quantity,
          date: fraction.day,
        }}
      />
    );

  return {
    checkBadge: splits.some((split) => split.check !== null),
    menuItem,
    top,
    section,
    sheets,
  };
}

/** The question a split with an unclear ratio asks, answered for everyone. */
function QuestionSheet({
  split,
  short,
  onClose,
}: {
  split: SplitRow;
  short: ShortContext;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [answer, setAnswer] = useState("");
  const [newUnits, setNewUnits] = useState("");
  const [oldUnits, setOldUnits] = useState("");
  const ratio = split.reported ?? split.ratio;
  const save = useMutation({
    mutationFn: (body: SplitWrite | undefined) =>
      body === undefined
        ? api("DELETE", `/api/v1/splits/${split.id}`)
        : api("PUT", `/api/v1/splits/${split.id}`, body),
    onSuccess: async () => {
      await refetchSplits(queryClient);
      onClose();
    },
  });
  const err = save.error;
  const errors = formErrors(
    err,
    answer === "another" ? { newUnits: "server", oldUnits: "server" } : {},
    { explain: (e) => dateRefusal(e) ?? refusalText(e, short) },
  );
  const options: [string, string][] = [
    ["same", t("split.question.same")],
    ["reported", t("split.question.reported", { ratio })],
    ["another", t("split.question.another")],
  ];
  const reported = (): [number, number] => {
    if (!split.reported) return [split.newUnits, split.oldUnits];
    const [n, o] = split.reported.split(":").map(Number);
    return [n, o];
  };
  return (
    <Sheet title={t("split.top.asking")} open onClose={onClose}>
      <Form
        label={t("split.top.asking")}
        error={err}
        onSubmit={() => {
          if (answer === "same") {
            save.mutate(undefined);
          } else if (answer === "reported") {
            const [n, o] = reported();
            save.mutate({ date: split.day, newUnits: n, oldUnits: o });
          } else if (answer === "another") {
            save.mutate({
              date: split.day,
              newUnits: Number(newUnits),
              oldUnits: Number(oldUnits),
            });
          }
        }}
      >
        <Stack gap="md">
          <Text>{t("split.question.line", { date: split.date, ratio })}</Text>
          <RadioList
            legend={t("split.question.legend")}
            name="split-answer"
            value={answer}
            options={options}
            onChange={setAnswer}
            required
          />
          {answer === "another" && (
            <Group>
              <GroupRow
                label={t("split.newUnits")}
                input={{
                  name: "newUnits",
                  value: newUnits,
                  onChange: setNewUnits,
                  inputMode: "numeric",
                  pattern: "[1-9][0-9]{0,6}",
                  placeholder: t("split.newUnits.placeholder"),
                  required: true,
                }}
                error={errors.field("newUnits")}
              />
              <GroupRow
                label={t("split.oldUnits")}
                input={{
                  name: "oldUnits",
                  value: oldUnits,
                  onChange: setOldUnits,
                  inputMode: "numeric",
                  pattern: "[1-9][0-9]{0,6}",
                  placeholder: t("split.oldUnits.placeholder"),
                  required: true,
                }}
                error={errors.field("oldUnits")}
              />
            </Group>
          )}
          <Text tone="muted">{t("split.question.note")}</Text>
          <FormAlert message={errors.alert} />
          <Submit pending={save.isPending}>{t("split.save")}</Submit>
        </Stack>
      </Form>
    </Sheet>
  );
}

/** What waits for the user on a split: trades already adjusted, a price-0 buy or sale, or a conflict. */
function CheckSheet({
  split,
  short,
  onClose,
  onEdit,
}: {
  split: SplitRow;
  short: ShortContext;
  onClose: () => void;
  onEdit: () => void;
}) {
  const queryClient = useQueryClient();
  const act = useMutation({
    mutationFn: (action: "fix" | "keep") =>
      api("POST", `/api/v1/splits/${split.id}/${action}`),
    onSuccess: async () => {
      await refetchSplits(queryClient);
      onClose();
    },
  });
  const name = splitName(split);
  if (split.check === "conflict")
    return (
      <Sheet title={t("split.check")} open onClose={onClose}>
        <Stack gap="md">
          <Text>{t("split.conflict.line", { name })}</Text>
          <Button variant="primary" wide onPress={onEdit}>
            {t("split.fix.correctSplit")}
          </Button>
        </Stack>
      </Sheet>
    );
  const adjusted = split.check === "adjusted";
  const sale = split.newUnits < split.oldUnits;
  const line = adjusted
    ? t("split.adjusted.line", { name })
    : sale
      ? t("split.added.sale", { name })
      : t("split.added.buy", { name });
  const fixLabel = adjusted
    ? t("split.fix.correct")
    : sale
      ? t("split.fix.removeSale")
      : t("split.fix.removeBuy");
  const trades: ListItem[] = split.trades.map((trade) => ({
    id: trade.id,
    title: trade.date,
    detail: adjusted
      ? t("split.trade.fix", { from: trade.from, to: trade.to })
      : trade.from,
    wrap: true,
  }));
  return (
    <Sheet title={t("split.check")} open onClose={onClose}>
      <Stack gap="md">
        <Text>{line}</Text>
        <List items={trades} />
        <Button
          variant="primary"
          wide
          disabled={act.isPending}
          onPress={() => act.mutate("fix")}
        >
          {fixLabel}
        </Button>
        <Button
          variant="secondary"
          wide
          disabled={act.isPending}
          onPress={() => act.mutate("keep")}
        >
          {t("split.keep")}
        </Button>
        <FormAlert message={refusalText(act.error, short)} />
      </Stack>
    </Sheet>
  );
}

/** The offer of a sale for the fraction a reverse split left. */
function FractionSheet({
  split,
  fraction,
  short,
  onClose,
  onSale,
}: {
  split: SplitRow;
  fraction: SplitFraction;
  short: ShortContext;
  onClose: () => void;
  onSale: () => void;
}) {
  const queryClient = useQueryClient();
  const keep = useMutation({
    mutationFn: () => api("POST", `/api/v1/splits/${split.id}/keep`),
    onSuccess: async () => {
      await refetchSplits(queryClient);
      onClose();
    },
  });
  return (
    <Sheet title={t("split.check")} open onClose={onClose}>
      <Stack gap="md">
        <Text>
          {t("split.fraction.line", {
            name: splitName(split),
            quantity: fraction.text,
            account: fraction.account,
          })}
        </Text>
        <Button
          variant="primary"
          wide
          disabled={keep.isPending}
          onPress={onSale}
        >
          {t("split.fraction.record")}
        </Button>
        <Button
          variant="secondary"
          wide
          disabled={keep.isPending}
          onPress={() => keep.mutate()}
        >
          {t("split.fraction.keep")}
        </Button>
        <FormAlert message={refusalText(keep.error, short)} />
      </Stack>
    </Sheet>
  );
}

/** The add and edit form of a split. */
function SplitFormSheet({
  id,
  split,
  isNew,
  today,
  locale,
  short,
  onClose,
  onRemove,
}: {
  id: string;
  split?: SplitRow;
  isNew: boolean;
  today: string;
  locale: string | undefined;
  short: ShortContext;
  onClose: () => void;
  onRemove?: () => void;
}) {
  const queryClient = useQueryClient();
  const [day, setDay] = useState(split?.day ?? today);
  const [newUnits, setNewUnits] = useState(split ? String(split.newUnits) : "");
  const [oldUnits, setOldUnits] = useState(split ? String(split.oldUnits) : "");
  const save = useMutation({
    mutationFn: (body: SplitWrite) =>
      isNew
        ? api("POST", `/api/v1/instruments/${id}/splits`, body)
        : api("PUT", `/api/v1/splits/${split?.id}`, body),
    onSuccess: async () => {
      await refetchSplits(queryClient);
      onClose();
    },
  });
  const err = save.error;
  const errors = formErrors(
    err,
    { date: "server", newUnits: "server", oldUnits: "server" },
    { explain: (e) => refusalText(e, short) },
  );
  const title = isNew
    ? t("split.add.submit")
    : t("split.ratioTitle", { ratio: split?.ratio ?? "" });
  return (
    <Sheet title={title} open onClose={onClose}>
      <Form
        label={title}
        error={err}
        onSubmit={() =>
          save.mutate({
            date: day,
            newUnits: Number(newUnits),
            oldUnits: Number(oldUnits),
          })
        }
      >
        <Stack gap="md">
          <Group>
            <DateField
              name="date"
              label={t("split.date")}
              defaultValue={day}
              value={day}
              onChange={setDay}
              today={today}
              max={today}
              locale={locale ?? "en-GB"}
              error={errors.field("date")}
              required
              previousMonthLabel={t("date.previousMonth")}
              nextMonthLabel={t("date.nextMonth")}
              todayLabel={t("date.today")}
              yesterdayLabel={t("date.yesterday")}
            />
            <GroupRow
              label={t("split.newUnits")}
              input={{
                name: "newUnits",
                value: newUnits,
                onChange: setNewUnits,
                inputMode: "numeric",
                pattern: "[1-9][0-9]{0,6}",
                placeholder: isNew
                  ? t("split.newUnits.placeholder")
                  : undefined,
                required: true,
              }}
              error={errors.field("newUnits")}
            />
            <GroupRow
              label={t("split.oldUnits")}
              input={{
                name: "oldUnits",
                value: oldUnits,
                onChange: setOldUnits,
                inputMode: "numeric",
                pattern: "[1-9][0-9]{0,6}",
                placeholder: isNew
                  ? t("split.oldUnits.placeholder")
                  : undefined,
                required: true,
              }}
              error={errors.field("oldUnits")}
            />
          </Group>
          <Text tone="muted">{t("split.note")}</Text>
          <FormAlert message={errors.alert} />
          {!isNew && split && split.status !== "unchanged" && onRemove && (
            <Button variant="secondary" wide onPress={onRemove}>
              {t("split.remove")}
            </Button>
          )}
          <Submit
            pending={save.isPending}
            needsChange={!isNew && split?.status !== "unchanged"}
          >
            {isNew ? t("split.add.submit") : t("split.save")}
          </Submit>
        </Stack>
      </Form>
    </Sheet>
  );
}

/** Confirming the removal of a split. */
function RemoveSheet({
  split,
  onClose,
}: {
  split: SplitRow;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  return (
    <ConfirmDelete
      title={t("split.remove")}
      line={t("split.remove.line", { name: splitName(split) })}
      open
      onClose={onClose}
      confirmLabel={t("split.remove")}
      explain={(e) => (e.code === "conflict" ? e.message : null)}
      onDelete={async () => {
        await api("DELETE", `/api/v1/splits/${split.id}`);
        await refetchSplits(queryClient);
        onClose();
      }}
    />
  );
}
