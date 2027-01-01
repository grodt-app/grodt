import {
  Button,
  Card,
  LastNext,
  type LastNextItem,
  type LastNextNote,
  Link,
  List,
  type ListItem,
  Notice,
  PageHeader,
  Section,
  Stack,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { weekdayNames } from "../calendar";
import { type MessageKey, t } from "../messages";
import { meQuery } from "../queries";
import { underSettings } from "../trails";
import { BackUpNowSheet } from "./backups/BackUpNow";
import { GenerateSheet, RevealSheet } from "./backups/Passphrase";
import { joinNames, usable, useBackupsScreen } from "./backups/shared";

/**
 * Settings → Backups: the last and next backup, the backups by kind, the passphrase, automatic
 * backups and how to restore. One request, formatted by the server; asked again each second while a run is busy.
 */
export function BackupsScreen() {
  const screen = useBackupsScreen();
  const locale = useQuery(meQuery).data?.locale ?? "en-GB";
  const [backUpNow, setBackUpNow] = useState(false);
  const [sheet, setSheet] = useState<"none" | "generate" | "show" | "download">(
    "none",
  );
  const [notice, setNotice] = useState<MessageKey | null>(null);
  const s = screen.data;
  const state = screen.isPending
    ? "loading"
    : screen.isError
      ? "error"
      : "ready";
  const retry = () => screen.refetch();
  if (!s)
    return (
      <>
        <PageHeader title={t("backups.title")} trail={underSettings()} />
        <Section title={t("backups.status")} state={state} onRetry={retry} />
      </>
    );
  const on = s.locations.filter((l) => l.on && usable(l, s));
  const last: LastNextItem = s.busy
    ? {
        label: t("backups.last.now"),
        value: t("backups.busy"),
        busy: true,
        line: t(on.length === 1 ? "backups.to.one" : "backups.to.other", {
          count: String(on.length),
        }),
      }
    : s.last === null
      ? {
          label: t("backups.last.label"),
          value: t("backups.last.never"),
          line: t("backups.last.none"),
        }
      : s.last.failed.length > 0
        ? {
            label: t("backups.last.label"),
            value: s.last.time,
            line: t("backups.last.failed", {
              names: joinNames(s.last.failed.map((f) => f.name)),
            }),
            lineTone: "danger",
          }
        : {
            label: t("backups.last.label"),
            value: s.last.time,
            line: t(
              s.last.stored === 1
                ? "backups.last.stored.one"
                : "backups.last.stored.other",
              { count: String(s.last.stored) },
            ),
          };
  const next: LastNextItem =
    s.next === null
      ? {
          label: t("backups.next.label"),
          value: t("backups.next.off"),
          line: t("backups.next.offLine"),
        }
      : {
          label: t("backups.next.label"),
          value: s.next,
          line: t(
            s.settings.frequency === "weekly"
              ? on.length === 1
                ? "backups.next.weekly.one"
                : "backups.next.weekly.other"
              : on.length === 1
                ? "backups.next.daily.one"
                : "backups.next.daily.other",
            { count: String(on.length) },
          ),
        };
  const notes: LastNextNote[] = [];
  if (!s.busy) {
    for (const failure of s.last?.failed ?? [])
      notes.push({
        tone: "danger",
        text: (
          <>
            {t("backups.failure", {
              name: failure.name,
              text: failure.text,
            })}{" "}
            <Link to={`/settings/backups/locations/${failure.location}`}>
              {t("backups.failure.open", { name: failure.name })}
            </Link>
          </>
        ),
      });
    if (!s.settings.passphraseSet)
      notes.push({ text: t("backups.note.noPassphrase") });
  }
  const kindRows: ListItem[] = s.kinds.map((k) => ({
    id: k.kind,
    avatar: <Tile icon={k.kind === "manual" ? "hand" : "repeat"} />,
    title: t(
      k.kind === "manual"
        ? k.count === 1
          ? "backups.kind.manual.one"
          : "backups.kind.manual.other"
        : k.count === 1
          ? "backups.kind.automatic.one"
          : "backups.kind.automatic.other",
      { count: String(k.count) },
    ),
    detail: t("backups.kind.detail", { size: k.size, newest: k.newest }),
    to: `/settings/backups/all/${k.kind}`,
  }));
  kindRows.push({
    id: "all",
    title: t("backups.seeAll", { count: String(s.backups.length) }),
    to: "/settings/backups/all",
  });
  return (
    <>
      <PageHeader title={t("backups.title")} trail={underSettings()} />
      {s.settings.restoredUnencrypted && (
        <Notice>{t("backups.restoredUnencrypted")}</Notice>
      )}
      {notice && <Notice>{t(notice)}</Notice>}
      <LastNext
        label={t("backups.status")}
        items={[last, next]}
        notes={notes}
        action={
          <Button
            disabled={s.busy}
            pending={s.busy}
            onPress={() => setBackUpNow(true)}
          >
            {t(s.busy ? "backups.backingUp" : "backups.backUpNow")}
          </Button>
        }
      />
      <Section
        title={t("backups.section.myBackups")}
        state={s.backups.length === 0 ? "empty" : "ready"}
        emptyLine={t("backups.empty")}
      >
        <List items={kindRows} />
      </Section>
      <Section title={t("backups.encryption")} framed={false}>
        <Stack gap="sm">
          <Card>
            <List
              items={
                s.settings.passphraseSet
                  ? [
                      {
                        id: "kit",
                        avatar: <Tile icon="download" />,
                        title: t("backups.encryption.kit"),
                        detail: t("backups.encryption.kit.detail"),
                        action: {
                          label: t("backups.encryption.kit.action"),
                          onPress: () => setSheet("download"),
                        },
                      },
                      {
                        id: "passphrase",
                        avatar: <Tile icon="eye" />,
                        title: t("backups.encryption.passphrase"),
                        detail:
                          s.settings.passphraseConfirmedAt === null
                            ? t("backups.encryption.passphrase.setShort")
                            : t("backups.encryption.passphrase.set", {
                                date: s.settings.passphraseConfirmedAt,
                              }),
                        action: {
                          label: t("backups.encryption.passphrase.action"),
                          onPress: () => setSheet("show"),
                        },
                      },
                      {
                        id: "new",
                        avatar: <Tile icon="lock" />,
                        title: t("backups.encryption.new"),
                        detail: t("backups.encryption.new.detail"),
                        action: {
                          label: t("backups.encryption.new.action"),
                          onPress: () => setSheet("generate"),
                        },
                      },
                    ]
                  : [
                      {
                        id: "none",
                        avatar: <Tile icon="unlock" />,
                        title: t("backups.encryption.none"),
                        detail: t("backups.encryption.none.detail"),
                        action: {
                          label: t("backups.encryption.none.action"),
                          onPress: () => setSheet("generate"),
                        },
                      },
                    ]
              }
            />
          </Card>
          <Text tone="muted">
            {t(
              s.settings.passphraseSet
                ? "backups.encryption.sealed"
                : "backups.encryption.local",
            )}
          </Text>
        </Stack>
      </Section>
      <Section title={t("backups.section.automatic")}>
        <List
          items={[
            s.settings.enabled
              ? {
                  id: "automatic",
                  avatar: <Tile icon="calendar" />,
                  title: t(
                    s.settings.frequency === "weekly"
                      ? "backups.schedule.weekly"
                      : "backups.schedule.daily",
                    {
                      time: s.settings.time,
                      weekday: weekdayNames(locale, 1, "long")[
                        (s.settings.weekday ?? 1) - 1
                      ],
                    },
                  ),
                  detail: t(
                    on.length === 1 ? "backups.to.one" : "backups.to.other",
                    { count: String(on.length) },
                  ),
                  to: "/settings/backups/automatic",
                }
              : {
                  id: "automatic",
                  avatar: <Tile icon="pause" />,
                  title: t("backups.schedule.off"),
                  detail: t("backups.schedule.offDetail"),
                  to: "/settings/backups/automatic",
                },
          ]}
        />
      </Section>
      <Section title={t("backups.restore")} framed={false}>
        <Text tone="muted">{t("backups.restore.line")}</Text>
      </Section>
      <BackUpNowSheet open={backUpNow} onClose={() => setBackUpNow(false)} />
      <GenerateSheet
        has={s.settings.passphraseSet}
        open={sheet === "generate"}
        onClose={() => setSheet("none")}
        onConfirmed={setNotice}
      />
      {s.settings.passphraseSet && (
        <RevealSheet
          mode={sheet === "download" ? "download" : "show"}
          open={sheet === "show" || sheet === "download"}
          onClose={() => setSheet("none")}
        />
      )}
    </>
  );
}
