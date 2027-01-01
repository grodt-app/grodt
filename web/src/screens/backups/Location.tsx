import {
  Badge,
  Card,
  ConfirmSheet,
  Form,
  FormAlert,
  Group,
  GroupRow,
  List,
  type ListItem,
  Notice,
  PageHeader,
  Section,
  Stack,
  Submit,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api";
import type {
  BackupItem,
  BackupLocation,
  BackupLocationChange,
  BackupsScreen,
  BackupTest,
} from "../../api.gen";
import { type FieldMessage, formError, formErrors } from "../../formErrors";
import { t } from "../../messages";
import { navigate } from "../../router";
import { automaticBackupsTrail } from "../../trails";
import { backupRow } from "./AllBackups";
import { BackupSheet } from "./BackupSheet";
import {
  backupsKey,
  keepOptions,
  locationIcon,
  stateLabel,
  usable,
  useBackupsScreen,
} from "./shared";

/** A location's page, or that it no longer exists. */
export function LocationScreen({ id }: { id: string }) {
  const screen = useBackupsScreen();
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
          title={t("backups.title")}
          trail={automaticBackupsTrail()}
        />
        <Section
          title={t("backups.status")}
          state={state}
          onRetry={() => screen.refetch()}
        />
      </>
    );
  const location = s.locations.find((l) => l.id === id);
  if (!location)
    return (
      <>
        <PageHeader
          title={t("backups.notFound.title")}
          trail={automaticBackupsTrail()}
        />
        <Notice>{t("backups.notFound.line")}</Notice>
      </>
    );
  return <LocationPage key={location.id} location={location} screen={s} />;
}

/** A location: its state and Test, its settings and connection, its removal, and the backups stored there. */
function LocationPage({
  location,
  screen,
}: {
  location: BackupLocation;
  screen: BackupsScreen;
}) {
  const queryClient = useQueryClient();
  const [removing, setRemoving] = useState(false);
  const [opened, setOpened] = useState<BackupItem | null>(null);
  const [name, setName] = useState(location.name);
  const [on, setOn] = useState(location.on);
  const [keep, setKeep] = useState(String(location.keep));
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      location.settings.map((setting) => [
        setting.key,
        setting.secret ? "" : (setting.value ?? ""),
      ]),
    ),
  );
  const test = useMutation({
    mutationFn: () =>
      api<BackupTest>("POST", `/api/v1/backup/locations/${location.id}/test`),
  });
  const save = useMutation({
    mutationFn: (body: BackupLocationChange) =>
      api<BackupsScreen>(
        "PUT",
        `/api/v1/backup/locations/${location.id}`,
        body,
      ),
    onSuccess: (s) => queryClient.setQueryData(backupsKey, s),
  });
  const remove = useMutation({
    mutationFn: () =>
      api<BackupsScreen>("DELETE", `/api/v1/backup/locations/${location.id}`),
    onSuccess: (s) => {
      queryClient.setQueryData(backupsKey, s);
      navigate("/settings/backups/automatic");
    },
  });
  const shown: Record<string, FieldMessage> = {
    ...(location.removable ? { name: "server" } : {}),
    on: "server",
    keep: "backups.keep.invalid",
  };
  for (const setting of location.settings)
    shown[`settings.${setting.key}`] = "server";
  const errors = formErrors(save.error, shown);
  const body = (): BackupLocationChange => {
    const settings: Record<string, string> = {};
    for (const setting of location.settings) {
      const value = values[setting.key] ?? "";
      if (!setting.secret || value !== "") settings[setting.key] = value;
    }
    return {
      name: location.removable && name !== location.name ? name : null,
      on,
      keep: Number(keep),
      settings: location.settings.length === 0 ? null : settings,
    };
  };
  const locked = !usable(location, screen);
  const hint = locked
    ? t("backups.location.needsPassphrase")
    : location.state === "needs_setup"
      ? t("backups.location.needsSetup")
      : undefined;
  const here = screen.backups.filter((b) => b.locations.includes(location.id));
  const failure = screen.last?.failed.find((f) => f.location === location.id);
  const base = {
    id: location.id,
    avatar: <Tile icon={locationIcon(location)} />,
    title: location.destinationName,
    detail:
      location.pluginId === null
        ? t("backups.location.builtIn")
        : t("backups.location.fromPlugin", {
            pluginId: location.pluginId,
          }),
    badge: <Badge>{stateLabel(location.state)}</Badge>,
    error: location.stateReason ?? undefined,
  };
  const items: ListItem[] = [
    location.state === "needs_setup"
      ? base
      : {
          ...base,
          action: {
            label: test.isPending ? t("backups.testing") : t("backups.test"),
            onPress: () => test.mutate(),
            disabled: test.isPending,
          },
        },
  ];
  if (failure)
    items.push({
      id: "failure",
      avatar: <Tile icon="alert" />,
      title: t("backups.location.lastFailed", {
        time: screen.last?.time ?? "",
      }),
      error: failure.text,
    });
  else if (here.length > 0)
    items.push({
      id: "stored",
      avatar: <Tile icon="history" />,
      title: t("backups.location.lastStored", { time: here[0].time }),
      detail: t(
        here.length === 1
          ? "backups.location.stored.one"
          : "backups.location.stored.other",
        { count: String(here.length) },
      ),
    });
  if (location.filesError !== null)
    items.push({
      id: "files",
      avatar: <Tile icon="alert" />,
      title: t("backups.location.filesError"),
      error: location.filesError,
    });
  return (
    <>
      <PageHeader
        title={location.name}
        trail={automaticBackupsTrail()}
        menu={
          location.removable
            ? [
                {
                  label: t("backups.location.remove"),
                  tone: "danger",
                  onSelect: () => setRemoving(true),
                },
              ]
            : undefined
        }
      />
      <Section title={t("backups.status")} framed={false}>
        <Stack gap="sm">
          <Card>
            <List items={items} />
          </Card>
          {test.data && (
            <Text
              role={test.data.ok ? "status" : "alert"}
              tone={test.data.ok ? "muted" : "danger"}
            >
              {test.data.ok
                ? t("backups.test.ok")
                : t("backups.test.failed", {
                    step: test.data.step ?? "",
                    message: test.data.message ?? "",
                  })}
            </Text>
          )}
          {test.error && (
            <Text role="alert" tone="danger">
              {formError(test.error)}
            </Text>
          )}
        </Stack>
      </Section>
      <Section title={t("backups.section.settings")} framed={false}>
        <Form error={save.error} onSubmit={() => save.mutate(body())}>
          <Group
            note={
              location.pluginId === null && location.folder !== null
                ? t("backups.location.folder.note")
                : undefined
            }
          >
            <GroupRow
              label={t("backups.location.on")}
              hint={hint}
              toggle={{
                name: "on",
                checked: on,
                onChange: setOn,
                disabled: locked || location.state === "needs_setup",
              }}
              error={errors.field("on")}
            />
            {location.pluginId === null && location.folder !== null && (
              <GroupRow
                label={t("backups.location.folder")}
                value={location.folder}
              />
            )}
            {location.removable && (
              <GroupRow
                label={t("backups.location.name")}
                input={{
                  name: "name",
                  value: name,
                  onChange: setName,
                  required: true,
                }}
                error={errors.field("name")}
              />
            )}
            <GroupRow
              label={t("backups.location.keep")}
              select={{
                name: "keep",
                value: keep,
                options: keepOptions(location.keep),
                onChange: setKeep,
              }}
              error={errors.field("keep")}
            />
          </Group>
          {location.settings.length > 0 && (
            <Group title={t("backups.location.connection")}>
              {location.settings.map((setting) => (
                <GroupRow
                  key={setting.key}
                  label={setting.label}
                  input={{
                    name: `setting-${setting.key}`,
                    value: values[setting.key] ?? "",
                    onChange: (value) =>
                      setValues((all) => ({
                        ...all,
                        [setting.key]: value,
                      })),
                    type: setting.secret ? "password" : "text",
                    placeholder:
                      setting.secret && setting.set
                        ? t("backups.location.setting.replaced")
                        : undefined,
                    autoComplete: setting.secret ? "new-password" : "off",
                    required:
                      setting.required && !(setting.secret && setting.set),
                  }}
                  error={errors.field(`settings.${setting.key}`)}
                />
              ))}
            </Group>
          )}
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
      {here.length > 0 && (
        <Section title={t("backups.section.backupsHere")}>
          {here.length > 4 ? (
            <List
              items={here.map((item) =>
                backupRow(item, screen, () => setOpened(item)),
              )}
              cap={4}
              seeAll={`/settings/backups/all?location=${encodeURIComponent(location.id)}`}
            />
          ) : (
            <List
              items={here.map((item) =>
                backupRow(item, screen, () => setOpened(item)),
              )}
            />
          )}
        </Section>
      )}
      {location.removable && (
        <ConfirmSheet
          title={t("backups.location.removeTitle", {
            name: location.name,
          })}
          line={t("backups.location.removeLine")}
          open={removing}
          onClose={() => {
            remove.reset();
            setRemoving(false);
          }}
          onConfirm={() => remove.mutate()}
          pending={remove.isPending}
          confirmLabel={t("backups.location.removeConfirm")}
          alert={remove.error ? formError(remove.error) : undefined}
          failure={remove.error}
        />
      )}
      <BackupSheet
        backup={opened}
        screen={screen}
        open={opened !== null}
        onClose={() => setOpened(null)}
      />
    </>
  );
}
