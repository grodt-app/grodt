import {
  Badge,
  List,
  type ListItem,
  PageHeader,
  Section,
  SegmentedControl,
  Tile,
} from "@grodt/piggybank";
import { useState } from "react";
import type { BackupItem, BackupsScreen } from "../../api.gen";
import { t } from "../../messages";
import { navigate, useSearch } from "../../router";
import { underAutomaticBackups, underBackups } from "../../trails";
import { BackupSheet } from "./BackupSheet";
import { joinNames, kindIcon, locationNames, useBackupsScreen } from "./shared";

/** A backup's row, as the list and a location's page show it. */
export function backupRow(
  item: BackupItem,
  screen: BackupsScreen,
  onPress: () => void,
): ListItem {
  return {
    id: item.name,
    avatar: <Tile icon={kindIcon(item)} />,
    title: item.time,
    detail: t("backups.list.detail", {
      size: item.size,
      locations: joinNames(locationNames(item.locations, screen)),
    }),
    badge:
      item.version !== null ? (
        <Badge>{t("backups.badge.before", { version: item.version })}</Badge>
      ) : item.kind === "manual" ? (
        <Badge>{t("backups.badge.manual")}</Badge>
      ) : undefined,
    onPress,
  };
}

/** The backups shown: every one or a kind, and a location's when the address names it. */
export function backupsShown(
  backups: BackupItem[],
  kind: string,
  location: string | null,
): BackupItem[] {
  const only = kind === "automatic" || kind === "manual" ? kind : "all";
  return backups.filter(
    (b) =>
      (only === "all" || b.kind === only) &&
      (location === null || b.locations.includes(location)),
  );
}

/** Every backup, or the automatic or manual ones, chosen from the path; one location's backups when the address names
 * it, and a backup opens its sheet. */
export function AllBackupsScreen({ kind }: { kind?: string }) {
  const screen = useBackupsScreen();
  const [opened, setOpened] = useState<BackupItem | null>(null);
  const location = new URLSearchParams(useSearch()).get("location");
  const s = screen.data;
  const only = kind === "automatic" || kind === "manual" ? kind : "all";
  const items = backupsShown(s?.backups ?? [], only, location);
  const here = location
    ? s?.locations.find((l) => l.id === location)
    : undefined;
  const state = screen.isPending
    ? "loading"
    : screen.isError
      ? "error"
      : items.length === 0
        ? "empty"
        : "ready";
  const options: [string, string][] = [
    ["all", t("backups.type.all")],
    ["automatic", t("backups.type.automatic")],
    ["manual", t("backups.type.manual")],
  ];
  return (
    <>
      <PageHeader
        title={here?.destinationName ?? t("backups.all.title")}
        trail={
          location
            ? [
                ...underAutomaticBackups(),
                ...(here
                  ? [
                      {
                        label: here.name,
                        to: `/settings/backups/locations/${encodeURIComponent(location)}`,
                      },
                    ]
                  : []),
              ]
            : underBackups()
        }
      />
      <SegmentedControl
        legend={t("backups.type")}
        name="kind"
        value={only}
        options={options}
        onChange={(value) => {
          const path =
            value === "all"
              ? "/settings/backups/all"
              : `/settings/backups/all/${value}`;
          navigate(
            location
              ? `${path}?location=${encodeURIComponent(location)}`
              : path,
          );
        }}
      />
      <Section
        title={
          s
            ? t(
                items.length === 1
                  ? "backups.count.one"
                  : "backups.count.other",
                { count: String(items.length) },
              )
            : t("backups.all.title")
        }
        state={state}
        onRetry={() => screen.refetch()}
        emptyLine={t("backups.list.empty")}
      >
        {s && (
          <List
            items={items.map((item) =>
              backupRow(item, s, () => setOpened(item)),
            )}
          />
        )}
      </Section>
      {s && (
        <BackupSheet
          backup={opened}
          screen={s}
          open={opened !== null}
          onClose={() => setOpened(null)}
        />
      )}
    </>
  );
}
