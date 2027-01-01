import {
  Badge,
  Form,
  FormAlert,
  IconButton,
  Inline,
  List,
  PageHeader,
  Section,
  SelectField,
  Sheet,
  Submit,
  Text,
  TextField,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api";
import type {
  List as ApiList,
  InstrumentCodes,
  MarketDataProvider,
  ProviderCodeSet,
  ProviderOrder,
} from "../api.gen";
import { formError, formErrors } from "../formErrors";
import { t } from "../messages";
import { settingsTrail } from "../trails";

/**
 * The market-data providers, under "plugins", so that enabling or disabling a plugin reads it again.
 */
export const marketDataProviders = {
  queryKey: ["plugins", "market-data-providers"],
  queryFn: () =>
    api<ApiList<MarketDataProvider>>("GET", "/api/v1/market-data-providers"),
};

/**
 * The enabled market-data providers in the order search asks them, with a move-up and a move-down button per row,
 * each of which stores the new order at once. Its query is under "plugins", so that enabling or disabling a
 * plugin reads it again.
 */
function ProviderOrderSection() {
  const providers = useQuery(marketDataProviders);
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: (ids: string[]) => {
      const body: ProviderOrder = { ids };
      return api<ApiList<MarketDataProvider>>(
        "PUT",
        "/api/v1/market-data-providers/order",
        body,
      );
    },
    onSuccess: (list) =>
      queryClient.setQueryData(marketDataProviders.queryKey, list),
    onError: () =>
      queryClient.invalidateQueries({
        queryKey: marketDataProviders.queryKey,
      }),
  });
  const items = providers.data?.items ?? [];
  const state = providers.isPending
    ? "loading"
    : providers.isError
      ? "error"
      : items.length === 0
        ? "empty"
        : "ready";
  const move = (i: number, j: number) => {
    const ids = items.map((p) => p.id);
    [ids[i], ids[j]] = [ids[j], ids[i]];
    save.mutate(ids);
  };
  const button = (i: number, up: boolean) => (
    <IconButton
      icon={up ? "chevron-up" : "chevron-down"}
      label={t(up ? "plugins.providers.up" : "plugins.providers.down", {
        name: items[i].name,
      })}
      disabled={save.isPending || (up ? i === 0 : i === items.length - 1)}
      onPress={() => move(i, up ? i - 1 : i + 1)}
    />
  );
  return (
    <Section
      title={t("marketData.order")}
      state={state}
      errorLine={t("section.error")}
      onRetry={() => providers.refetch()}
      emptyLine={t("marketData.order.empty")}
    >
      <Text tone="muted">{t("plugins.providers.note")}</Text>
      <List
        items={items.map((p, i) => ({
          id: p.id,
          title: `${i + 1}. ${p.name}`,
          actions: (
            <Inline gap="xs">
              {button(i, true)}
              {button(i, false)}
            </Inline>
          ),
        }))}
      />
      <FormAlert message={save.error ? formError(save.error) : undefined} />
    </Section>
  );
}

/**
 * The equities no market-data provider can map ("needs a symbol"), and those with a provider code a user set, each
 * with its codes and Set code, which sets or removes the code of one provider. Nothing while there are
 * none.
 */
function ProviderCodesSection() {
  const codes = useQuery({
    queryKey: ["plugins", "provider-codes"],
    queryFn: () =>
      api<ApiList<InstrumentCodes>>("GET", "/api/v1/provider-codes"),
  });
  const providers = useQuery(marketDataProviders);
  const [editingId, setEditing] = useState<string | null>(null);
  const items = codes.data?.items ?? [];
  const editing = items.find((i) => i.instrumentId === editingId) ?? null;
  const name = (id: string) =>
    providers.data?.items.find((p) => p.id === id)?.name ?? id;
  if (items.length === 0) return null;
  return (
    <Section title={t("plugins.codes")}>
      <Text tone="muted">{t("plugins.codes.note")}</Text>
      <List
        items={items.map((i) => ({
          id: i.instrumentId,
          title: `${i.symbol} · ${i.exchange}`,
          detail: `${i.name} · ${i.currency}`,
          badge: i.needsSymbol ? (
            <Badge>{t("plugins.codes.needsSymbol")}</Badge>
          ) : undefined,
          note:
            i.codes
              .map((c) =>
                t("plugins.codes.code", {
                  provider: name(c.providerId),
                  code: c.code,
                }),
              )
              .join(". ") || undefined,
          action: {
            label: t("plugins.codes.set"),
            onPress: () => setEditing(i.instrumentId),
            accessibleLabel: t("plugins.codes.set.label", {
              symbol: i.symbol,
            }),
          },
        }))}
      />
      <Sheet
        title={t("plugins.codes.title", {
          symbol: editing ? `${editing.symbol} · ${editing.exchange}` : "",
        })}
        open={editing !== null}
        onClose={() => setEditing(null)}
      >
        {editing && (
          <CodeForm
            item={editing}
            providers={providers.data?.items ?? []}
            onDone={() => setEditing(null)}
          />
        )}
      </Sheet>
    </Section>
  );
}

/** A form of one provider's code for an equity: the provider, and the code, empty to remove it. */
function CodeForm({
  item,
  providers,
  onDone,
}: {
  item: InstrumentCodes;
  providers: MarketDataProvider[];
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const [provider, setProvider] = useState(
    item.codes[0]?.providerId ?? providers[0]?.id ?? "",
  );
  const save = useMutation({
    mutationFn: (f: FormData) => {
      const body: ProviderCodeSet = {
        instrumentId: item.instrumentId,
        providerId: provider,
        code: String(f.get("code") ?? ""),
      };
      return api<ApiList<InstrumentCodes>>(
        "PUT",
        "/api/v1/provider-codes",
        body,
      );
    },
    onSuccess: (list) => {
      queryClient.setQueryData(["plugins", "provider-codes"], list);
      onDone();
    },
  });
  const current = item.codes.find((c) => c.providerId === provider)?.code;
  const errors = formErrors(save.error, {
    providerId: "plugins.codes.provider.invalid",
    code: "plugins.codes.invalid",
  });
  return (
    <Form onSubmit={(data) => save.mutate(data)}>
      <SelectField
        name="providerId"
        label={t("plugins.codes.provider")}
        options={providers.map((p) => [p.id, p.name])}
        value={provider}
        onChange={setProvider}
        error={errors.field("providerId")}
      />
      <TextField
        // A new field per provider, so that it starts with that provider's code.
        key={provider}
        name="code"
        label={t("plugins.codes.codeField")}
        hint={t("plugins.codes.hint")}
        autoComplete="off"
        defaultValue={current ?? ""}
        error={errors.field("code")}
      />
      <FormAlert message={errors.alert} />
      <Submit pending={save.isPending}>{t("form.save")}</Submit>
    </Form>
  );
}

/**
 * Settings → Market data: the enabled market-data providers in the order search asks them, and the provider codes
 * of the equities that need one.
 */
export function MarketDataScreen() {
  return (
    <>
      <PageHeader trail={settingsTrail()} title={t("marketData.title")} />
      <ProviderOrderSection />
      <ProviderCodesSection />
    </>
  );
}
