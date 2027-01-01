import {
  Form,
  FormAlert,
  Group,
  GroupRow,
  PageHeader,
  Section,
  Submit,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api";
import type {
  BackupLocation,
  BackupSettingsUpdate,
  BackupsScreen,
} from "../../api.gen";
import { timeZones, weekdayNames } from "../../calendar";
import { formErrors } from "../../formErrors";
import { t } from "../../messages";
import { meQuery, screenQuery } from "../../queries";
import { backupsTrail } from "../../trails";
import { AddLocationSheet } from "./AddLocation";
import {
  backupsKey,
  joinNames,
  locationIcon,
  stateLabel,
  usable,
  useBackupsScreen,
} from "./shared";

/** A location's row, linking to its page, with its keep count or why it cannot take backups. */
function locationRow(l: BackupLocation, screen: BackupsScreen) {
  return (
    <GroupRow
      key={l.id}
      to={`/settings/backups/locations/${l.id}`}
      avatar={<Tile icon={locationIcon(l)} size="small" />}
      label={l.name}
      hint={
        !usable(l, screen)
          ? t("backups.location.needsPassphrase")
          : l.state !== "ready"
            ? stateLabel(l.state)
            : l.pluginId === null && l.folder !== null
              ? t("backups.storing.keepsIn", {
                  folder: l.folder,
                  keep: String(l.keep),
                })
              : t("backups.storing.keeps", { keep: String(l.keep) })
      }
    />
  );
}

/** Automatic backups: the schedule, the locations in use and those off, and adding a location. */
export function AutomaticScreen() {
  const screen = useBackupsScreen();
  const [adding, setAdding] = useState(false);
  const s = screen.data;
  const state = screen.isPending
    ? "loading"
    : screen.isError
      ? "error"
      : "ready";
  if (!s)
    return (
      <>
        <PageHeader
          title={t("backups.automatic.title")}
          trail={backupsTrail()}
        />
        <Section
          title={t("backups.schedule")}
          state={state}
          onRetry={() => screen.refetch()}
        />
      </>
    );
  const on = s.locations.filter((l) => l.on);
  const off = s.locations.filter((l) => !l.on);
  return (
    <>
      <PageHeader title={t("backups.automatic.title")} trail={backupsTrail()} />
      <ScheduleSection screen={s} />
      <Section title={t("backups.section.storing")} framed={false}>
        <Group>
          {on.length === 0 ? (
            <GroupRow label={t("backups.storing.none")} value="" />
          ) : (
            on.map((l) => locationRow(l, s))
          )}
        </Group>
      </Section>
      <Section title={t("backups.section.notInUse")} framed={false}>
        <Group note={t("backups.notInUse.note")}>
          {off.map((l) => locationRow(l, s))}
          {s.addableDestinations.length > 0 && (
            <GroupRow
              onPress={() => setAdding(true)}
              avatar={<Tile icon="plus" size="small" />}
              label={t("backups.location.add")}
              value={joinNames(s.addableDestinations.map((d) => d.name))}
            />
          )}
          <GroupRow
            to="/settings/plugins"
            avatar={<Tile icon="plugin" size="small" />}
            label={t(
              s.addableDestinations.length > 0
                ? "backups.location.plugins.more"
                : "backups.location.plugins",
            )}
            value={t("backups.location.plugins.value")}
          />
        </Group>
      </Section>
      <AddLocationSheet open={adding} onClose={() => setAdding(false)} />
    </>
  );
}

/** The schedule: on or off, daily or weekly on a weekday, a time and a time zone. */
function ScheduleSection({ screen }: { screen: BackupsScreen }) {
  const queryClient = useQueryClient();
  const locale = useQuery(meQuery).data?.locale ?? "en-GB";
  const settings = screen.settings;
  const [enabled, setEnabled] = useState(settings.enabled);
  const [frequency, setFrequency] = useState(
    settings.frequency === "weekly" ? "weekly" : "daily",
  );
  const [weekday, setWeekday] = useState(String(settings.weekday ?? 1));
  const [time, setTime] = useState(settings.time);
  const [timeZone, setTimeZone] = useState(settings.timeZone);
  const save = useMutation({
    mutationFn: (body: BackupSettingsUpdate) =>
      api<BackupsScreen>("PUT", "/api/v1/backup/settings", body),
    onSuccess: (s) => {
      queryClient.setQueryData(backupsKey, s);
      queryClient.invalidateQueries({ queryKey: screenQuery("jobs").queryKey });
    },
  });
  const weekly = frequency === "weekly";
  const errors = formErrors(save.error, {
    frequency: "backups.frequency.invalid",
    ...(weekly ? { weekday: "backups.weekday.invalid" } : {}),
    time: "backups.time.invalid",
    timeZone: "field.timeZone.invalid",
  });
  const days: [string, string][] = weekdayNames(locale, 1, "long").map(
    (name, i) => [String(i + 1), name],
  );
  const zones: [string, string][] = timeZones(settings.timeZone).map((z) => [
    z,
    z.replaceAll("_", " "),
  ]);
  return (
    <Section title={t("backups.schedule")} framed={false}>
      <Form
        error={save.error}
        onSubmit={() =>
          save.mutate({
            enabled,
            frequency,
            weekday: weekly ? Number(weekday) : null,
            time,
            timeZone,
            locations: null,
          })
        }
      >
        <Group
          note={t(
            enabled ? "backups.automatic.noteOn" : "backups.automatic.noteOff",
          )}
        >
          <GroupRow
            label={t("backups.automatic.enabled")}
            toggle={{ name: "enabled", checked: enabled, onChange: setEnabled }}
          />
          {enabled && (
            <GroupRow
              label={t("backups.automatic.repeat")}
              select={{
                name: "frequency",
                value: frequency,
                options: [
                  ["daily", t("backups.frequency.daily")],
                  ["weekly", t("backups.frequency.weekly")],
                ],
                onChange: setFrequency,
              }}
              error={errors.field("frequency")}
            />
          )}
          {enabled && weekly && (
            <GroupRow
              label={t("backups.automatic.day")}
              select={{
                name: "weekday",
                value: weekday,
                options: days,
                onChange: setWeekday,
              }}
              error={errors.field("weekday")}
            />
          )}
          {enabled && (
            <GroupRow
              label={t("backups.time")}
              input={{
                name: "time",
                type: "time",
                value: time,
                onChange: setTime,
              }}
              error={errors.field("time")}
            />
          )}
          {enabled && (
            <GroupRow
              label={t("field.timeZone")}
              select={{
                name: "timeZone",
                value: timeZone,
                options: zones,
                onChange: setTimeZone,
              }}
              error={errors.field("timeZone")}
            />
          )}
        </Group>
        <FormAlert message={errors.alert} />
        {save.isSuccess && (
          <Text role="status" tone="muted">
            {t("form.saved")}
          </Text>
        )}
        <Submit pending={save.isPending} needsChange baseline={save.data}>
          {t("form.save")}
        </Submit>
      </Form>
    </Section>
  );
}
