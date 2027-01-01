import {
  Avatar,
  type AvatarIcon,
  Button,
  decimalText,
  Form,
  FormAlert,
  List,
  PageHeader,
  Section,
  SelectField,
  Sheet,
  Submit,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api";
import type {
  PlanLine,
  PlanLineCreate,
  PlanLineUpdate,
  Portfolio,
} from "../api.gen";
import { ConfirmDelete } from "../ConfirmDelete";
import { formErrors } from "../formErrors";
import { t } from "../messages";
import { readDecimal } from "../money";
import {
  meQuery,
  planLinesQuery,
  portfoliosQuery,
  refetchPlan,
} from "../queries";
import { AmountHero } from "./CashForm";
import { lineDetail, lineTitle, PLAN_PERIODS, periodLabel } from "./planLines";

/** The /plan page: the user's plan lines, each opening the sheet that edits or deletes it. */
export function Plan() {
  const lines = useQuery(planLinesQuery);
  const portfoliosQueryData = useQuery(portfoliosQuery);
  const locale = useQuery(meQuery).data?.locale ?? "en-GB";
  const [sheet, setSheet] = useState<{ line?: PlanLine } | null>(null);
  const items = lines.data?.items;
  const portfolios = portfoliosQueryData.data?.items;
  const close = () => setSheet(null);
  return (
    <>
      <PageHeader title={t("plan.title")} titleHidden />
      <Section
        title={t("plan.title")}
        onAdd={() => setSheet({})}
        addLabel={t("plan.add")}
        state={
          !items || !portfolios
            ? "loading"
            : items.length === 0
              ? "empty"
              : "ready"
        }
        emptyLine={t("plan.empty")}
        emptyAddLabel={t("plan.add")}
      >
        {items && portfolios && items.length > 0 && (
          <List
            items={items.map((line) => {
              const portfolio = portfolios.find(
                (p) => p.id === line.portfolioId,
              );
              return {
                id: line.id,
                avatar: (
                  <Avatar
                    icon={(portfolio?.icon as AvatarIcon | null) ?? null}
                  />
                ),
                title: lineTitle(line, portfolios),
                detail: lineDetail(line, locale),
                wrap: true,
                onPress: () => setSheet({ line }),
              };
            })}
          />
        )}
      </Section>
      <PlanLineSheet
        open={sheet !== null}
        onClose={close}
        line={sheet?.line}
        portfolios={portfolios ?? []}
      />
    </>
  );
}

/** The sheet that adds a plan line, or edits and deletes one when given. */
function PlanLineSheet({
  open,
  onClose,
  line,
  portfolios,
}: {
  open: boolean;
  onClose: () => void;
  line?: PlanLine;
  portfolios: Portfolio[];
}) {
  const [deleting, setDeleting] = useState(false);
  const queryClient = useQueryClient();
  const close = () => {
    setDeleting(false);
    onClose();
  };
  return (
    <>
      <Sheet title={t("plan.line")} open={open} onClose={close}>
        <PlanLineForm
          line={line}
          portfolios={portfolios}
          onSaved={close}
          onDelete={line ? () => setDeleting(true) : undefined}
        />
      </Sheet>
      {line && (
        <ConfirmDelete
          title={t("plan.delete")}
          line={t("plan.delete.line")}
          open={deleting}
          onClose={() => setDeleting(false)}
          onDelete={async () => {
            await api("DELETE", `/api/v1/plan-lines/${line.id}`);
            await refetchPlan(queryClient);
            close();
          }}
        />
      )}
    </>
  );
}

function PlanLineForm({
  line,
  portfolios,
  onSaved,
  onDelete,
}: {
  line?: PlanLine;
  portfolios: Portfolio[];
  onSaved: () => void;
  onDelete?: () => void;
}) {
  const queryClient = useQueryClient();
  const me = useQuery(meQuery).data;
  const locale = me?.locale ?? "en-GB";
  const save = useMutation({
    mutationFn: (body: PlanLineCreate & PlanLineUpdate) =>
      line
        ? api<PlanLine>("PATCH", `/api/v1/plan-lines/${line.id}`, body)
        : api<PlanLine>("POST", "/api/v1/plan-lines", body),
    onSuccess: async () => {
      await refetchPlan(queryClient);
      onSaved();
    },
  });
  const errors = formErrors(save.error, {
    portfolioId: "server",
    "amount.amount": "server",
    "amount.currency": "server",
    period: "server",
  });
  const portfolioDefault = line
    ? (line.portfolioId ?? "")
    : (portfolios[0]?.id ?? "");
  return (
    <>
      <Form
        error={save.error}
        onSubmit={(data) => {
          const portfolioId = String(data.get("portfolioId") ?? "");
          save.mutate({
            portfolioId: portfolioId === "" ? null : portfolioId,
            amount: {
              amount:
                readDecimal(String(data.get("amount") ?? ""), locale) ?? "",
              currency: String(data.get("currency") ?? ""),
            },
            period: String(data.get("period") ?? ""),
          });
        }}
      >
        <SelectField
          name="portfolioId"
          label={t("field.portfolio")}
          options={[
            ...portfolios.map((p): [string, string] => [p.id, p.name]),
            ["", t("field.portfolio.none")],
          ]}
          defaultValue={portfolioDefault}
          error={errors.field("portfolioId")}
        />
        <AmountHero
          name="amount"
          currencyName="currency"
          label={t("field.amount")}
          defaultValue={line ? decimalText(line.amount.amount, locale) : ""}
          currency={line?.amount.currency ?? me?.homeCurrency ?? ""}
          amountError={errors.field("amount.amount")}
          currencyError={errors.field("amount.currency")}
          locale={locale}
        />
        <SelectField
          name="period"
          label={t("plan.period")}
          options={PLAN_PERIODS.map((period): [string, string] => [
            period,
            periodLabel(period),
          ])}
          defaultValue={line?.period ?? "monthly"}
          error={errors.field("period")}
        />
        <FormAlert message={errors.alert} />
        <Submit pending={save.isPending} needsChange={!!line}>
          {t("form.save")}
        </Submit>
      </Form>
      {onDelete && (
        <Button variant="danger" onPress={onDelete}>
          {t("plan.delete")}
        </Button>
      )}
    </>
  );
}
