import {
  Button,
  FormAlert,
  Group,
  GroupRow,
  List,
  type MenuItem,
  Notice,
  PageHeader,
  Section,
  Sheet,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api";
import type { Plugin, PluginSettings } from "../../api.gen";
import { formError } from "../../formErrors";
import { type MessageKey, t } from "../../messages";
import { refetchPlugins } from "../../queries";
import { navigate } from "../../router";
import { underPlugins } from "../../trails";
import { marketDataProviders } from "../MarketData";
import { usePluginList } from "./list";
import {
  headerAction,
  limitLine,
  menuActions,
  missingSettings,
  searchPosition,
  settingValue,
  sourceValue,
} from "./page";
import {
  addedList,
  EnableForm,
  RemoveSheet,
  SettingsForm,
  TokenForm,
  UpdateForm,
} from "./sheets";

/** What sheet is open: one at a time, and none when null. */
type SheetName =
  | "enable"
  | "settings"
  | "limits"
  | "mySettings"
  | "update"
  | "token"
  | "remove";

/**
 * One plugin's page: its state and actions, what is wrong with it, its settings, its outside services, the settings
 * each user sets for themselves, what it adds, and its version and source. Each change is its own sheet.
 */
export function PluginPage({ id }: { id: string }) {
  const { plugins, items, setAwaiting, awaiting } = usePluginList();
  const queryClient = useQueryClient();
  const [sheet, setSheet] = useState<SheetName | null>(null);
  const p = items.find((item) => item.id === id) ?? null;
  const path = `/api/v1/plugins/${id}/settings`;
  const configurable =
    (p?.asks?.settings.length ?? 0) + (p?.asks?.providers.length ?? 0) > 0;
  const settings = useQuery({
    queryKey: ["plugins", "settings", path],
    queryFn: () => api<PluginSettings>("GET", path),
    enabled: configurable,
  });
  const marketData = useQuery(marketDataProviders);
  const disable = useMutation({
    mutationFn: (pluginId: string) =>
      api<Plugin>("POST", `/api/v1/plugins/${pluginId}/disable`),
    onSettled: () => refetchPlugins(queryClient),
  });
  if (plugins.isPending || plugins.isError)
    return (
      <>
        <PageHeader trail={underPlugins()} title={t("plugins.title")} />
        <Section
          title={t("plugins.installed")}
          state={plugins.isPending ? "loading" : "error"}
          errorLine={t("section.error")}
          onRetry={() => plugins.refetch()}
        />
      </>
    );
  if (!p)
    return (
      <>
        <PageHeader trail={underPlugins()} title={t("plugins.title")} />
        {awaiting?.kind === "installed" && awaiting.id === id ? (
          <Section state="loading" />
        ) : (
          <Text>{t("plugins.page.missing")}</Text>
        )}
      </>
    );

  const name = p.name ?? p.id;
  const status = t(`plugins.status.${p.status}` as MessageKey);
  const line = p.version ? `${status} · ${p.version}` : status;
  const action = headerAction(p);
  const from = sourceValue(p.source);
  const missing = settings.data ? missingSettings(settings.data.settings) : [];
  const added = p.asks
    ? addedList(p.asks).filter(
        ([key]) =>
          key !== "plugins.added.settings" && key !== "plugins.added.providers",
      )
    : [];
  const position = searchPosition(marketData.data?.items ?? [], p.id);
  const menu: MenuItem[] = menuActions(p).map((kind) => {
    if (kind === "disable")
      return {
        label: t("plugins.disable"),
        onSelect: () => {
          if (!disable.isPending) disable.mutate(p.id);
        },
      };
    if (kind === "token")
      return {
        label: t("plugins.page.token"),
        onSelect: () => setSheet("token"),
      };
    return {
      label: t("plugins.page.remove"),
      tone: "danger",
      onSelect: () => setSheet("remove"),
    };
  });
  return (
    <>
      <PageHeader
        trail={underPlugins()}
        avatar={<Tile icon="puzzle" />}
        title={name}
        line={line}
        action={
          action && (
            <Button
              variant="secondary"
              onPress={() =>
                setSheet(action.kind === "update" ? "update" : "enable")
              }
            >
              {action.kind === "update"
                ? t("plugins.page.update", { tag: action.tag })
                : t(
                    action.kind === "confirm"
                      ? "plugins.confirm"
                      : "plugins.enable",
                  )}
            </Button>
          )
        }
        menu={menu}
      />
      <FormAlert
        message={disable.error ? formError(disable.error) : undefined}
      />
      {p.error && <Notice tone="error">{p.error}</Notice>}
      {p.source.checkError && (
        <Notice tone="error">{p.source.checkError}</Notice>
      )}
      {p.status === "needs_setup" && (
        <Section title={t("plugins.page.needsYou")}>
          <List
            items={[
              {
                id: "setup",
                title:
                  settings.data && missing.length > 0
                    ? t("plugins.page.needsSetup", {
                        names: missing.join(", "),
                      })
                    : t("plugins.needsSetup"),
                detail: t("plugins.page.needsYou.detail"),
                onPress: () => setSheet("settings"),
              },
            ]}
          />
        </Section>
      )}
      {p.added && (
        <Notice>
          {t("plugins.added", {
            version: p.version ?? "",
            list: addedList(p.added)
              .map(([key, names]) =>
                names ? `${t(key)} ${names.join(", ")}` : t(key),
              )
              .join("; "),
          })}
        </Notice>
      )}
      {p.description && <Text tone="muted">{p.description}</Text>}
      {settings.data && settings.data.settings.length > 0 && (
        <Group title={t("plugins.page.settings")}>
          {settings.data.settings.map((s) => (
            <GroupRow
              key={s.key}
              label={s.label}
              value={settingValue(s)}
              onPress={() => setSheet("settings")}
            />
          ))}
        </Group>
      )}
      {settings.data && settings.data.providers.length > 0 && (
        <Group
          title={t("plugins.page.services")}
          note={t("plugins.page.services.note")}
        >
          {settings.data.providers.map((provider) => (
            <GroupRow
              key={provider.name}
              label={provider.name}
              value={limitLine(provider)}
              onPress={() => setSheet("limits")}
            />
          ))}
        </Group>
      )}
      {p.perUserSettings && p.status !== "disabled" && (
        <Group>
          <GroupRow
            label={t("plugins.mySettings")}
            onPress={() => setSheet("mySettings")}
          />
        </Group>
      )}
      {(added.length > 0 || position) && (
        <Group title={t("plugins.page.adds")}>
          {added.map(([key, names]) => (
            <GroupRow
              key={key}
              label={t(key)}
              value={names?.join(", ") ?? ""}
            />
          ))}
          {position && (
            <GroupRow
              label={t("plugins.page.order")}
              value={t("plugins.page.order.value", {
                n: String(position.n),
                count: String(position.count),
              })}
              to="/settings/market-data"
            />
          )}
        </Group>
      )}
      <Group title={t("plugins.page.about")}>
        {p.source.kind === "github" ? (
          <GroupRow
            label={t("plugins.page.version")}
            value={p.version ?? ""}
            onPress={() => setSheet("update")}
          />
        ) : (
          <GroupRow label={t("plugins.page.version")} value={p.version ?? ""} />
        )}
        {from !== undefined && (
          <GroupRow label={t("plugins.page.from")} value={from} />
        )}
        <GroupRow
          label={t("plugins.page.for")}
          value={t(
            p.installation
              ? "plugins.page.for.everyone"
              : "plugins.page.for.each",
          )}
        />
        <GroupRow label={t("plugins.page.id")} value={p.id} />
      </Group>
      <Sheet
        title={t(p.added ? "plugins.confirm.title" : "plugins.enable.title", {
          name,
        })}
        open={sheet === "enable"}
        onClose={() => setSheet(null)}
      >
        {sheet === "enable" && (
          <EnableForm plugin={p} onDone={() => setSheet(null)} />
        )}
      </Sheet>
      <Sheet
        title={t("plugins.setup.title", { name })}
        open={sheet === "settings"}
        onClose={() => setSheet(null)}
      >
        {sheet === "settings" && (
          <SettingsForm
            plugin={p}
            mode="settings"
            onDone={() => setSheet(null)}
          />
        )}
      </Sheet>
      <Sheet
        title={t("plugins.page.limits.title", { name })}
        open={sheet === "limits"}
        onClose={() => setSheet(null)}
      >
        {sheet === "limits" && (
          <SettingsForm
            plugin={p}
            mode="limits"
            onDone={() => setSheet(null)}
          />
        )}
      </Sheet>
      <Sheet
        title={t("plugins.mySettings.title")}
        open={sheet === "mySettings"}
        onClose={() => setSheet(null)}
      >
        {sheet === "mySettings" && (
          <SettingsForm plugin={p} mode="mine" onDone={() => setSheet(null)} />
        )}
      </Sheet>
      <Sheet
        title={t("plugins.page.update.title", { name })}
        open={sheet === "update"}
        onClose={() => setSheet(null)}
      >
        {sheet === "update" && (
          <UpdateForm
            plugin={p}
            initialTag={p.source.latestTag ?? undefined}
            onUpdated={(version) => {
              setAwaiting({ kind: "updated", id: p.id, version });
              setSheet(null);
            }}
          />
        )}
      </Sheet>
      <Sheet
        title={t("plugins.page.token")}
        open={sheet === "token"}
        onClose={() => setSheet(null)}
      >
        {sheet === "token" && <TokenForm plugin={p} />}
      </Sheet>
      {sheet === "remove" && (
        <RemoveSheet
          plugin={p}
          onClose={() => setSheet(null)}
          onRemoved={() => {
            setAwaiting({ kind: "removed", id: p.id });
            navigate("/settings/plugins");
          }}
        />
      )}
    </>
  );
}
