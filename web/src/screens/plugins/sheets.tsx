import {
  BulletList,
  ConfirmSheet,
  FieldGroup,
  Form,
  FormAlert,
  Group,
  GroupRow,
  SelectField,
  Submit,
  Text,
  TextField,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { ApiError, api } from "../../api";
import type {
  Plugin,
  PluginAsks,
  PluginData,
  PluginEnable,
  PluginInstall,
  PluginPreview,
  PluginRelease,
  PluginReleases,
  PluginRemoveRequest,
  PluginSettings,
  PluginSettingsUpdate,
  PluginTokenRequest,
  PluginUpdateInstallRequest,
  PluginUpdateRequest,
  ProviderLimits,
} from "../../api.gen";
import { type FieldMessage, formError, formErrors } from "../../formErrors";
import { type MessageKey, t } from "../../messages";
import { refetchPlugins } from "../../queries";

/**
 * What an update asks for that was not confirmed (or a manifest asks for), by kind, leaving out the empty kinds. A
 * kind that asks for no names, such as the server's own network, is its message alone.
 */
export function addedList(added: PluginAsks): [MessageKey, string[] | null][] {
  const list: [MessageKey, string[] | null][] = [
    ["plugins.added.settings", added.settings],
    ["plugins.added.jobs", added.jobs],
    ["plugins.added.providers", added.providers],
    ["plugins.added.marketDataProviders", added.marketDataProviders],
    ["plugins.added.collections", added.collections],
    ["plugins.added.instrumentKinds", added.instrumentKinds],
    ["plugins.added.backupDestinations", added.backupDestinations],
  ];
  if (added.privateNetwork) {
    list.push(["plugins.added.privateNetwork", null]);
  }
  return list.filter(([, names]) => names === null || names.length > 0);
}

/**
 * The trust notice of a plugin, with what is new when an update asks for more, and Enable or Confirm, which confirms
 * it.
 */
export function EnableForm({
  plugin,
  onDone,
}: {
  plugin: Plugin;
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const enable = useMutation({
    mutationFn: () => {
      const body: PluginEnable = {
        acknowledged: true,
        revision: plugin.revision,
      };
      return api<Plugin>("POST", `/api/v1/plugins/${plugin.id}/enable`, body);
    },
    // A 409: the folder changed since it was shown, so the list is read again and the sheet shows it as it is now.
    onError: () => refetchPlugins(queryClient),
    onSuccess: async () => {
      await refetchPlugins(queryClient);
      onDone();
    },
  });
  return (
    <Form onSubmit={() => enable.mutate()}>
      {plugin.added && (
        <>
          <Text>
            {t("plugins.added.title", { version: plugin.version ?? "" })}
          </Text>
          <BulletList
            items={addedList(plugin.added).map(([key, names]) =>
              names ? `${t(key)}: ${names.join(", ")}` : t(key),
            )}
          />
        </>
      )}
      <Text>{t("plugins.notice")}</Text>
      {plugin.installation && <Text>{t("plugins.notice.installation")}</Text>}
      <FormAlert
        message={
          enable.error
            ? enable.error instanceof ApiError && enable.error.status === 409
              ? t("plugins.changed")
              : formError(enable.error)
            : undefined
        }
      />
      <Submit pending={enable.isPending}>
        {t(plugin.added ? "plugins.confirm" : "plugins.enable")}
      </Submit>
    </Form>
  );
}

/** The releases to choose from: without the pre-releases unless show is set. */
export function installableReleases(
  releases: PluginRelease[],
  show: boolean,
): PluginRelease[] {
  return releases.filter((r) => show || !r.prerelease);
}

/** The release notes of a plugin: the sheet's line for them and their text, and nothing when it has none. */
export function ReleaseNotes({ notes }: { notes: string }) {
  if (notes === "") return null;
  return (
    <>
      <Text>{t("plugins.install.notes")}</Text>
      <Text preserveLines>{notes}</Text>
    </>
  );
}

/**
 * A user updates a plugin installed from GitHub to a newer release: the version it finds, its pre-releases on
 * request, and what it holds and adds.
 */
export function UpdateForm({
  plugin,
  initialTag,
  onUpdated,
}: {
  plugin: Plugin;
  initialTag?: string;
  onUpdated: (version: string) => void;
}) {
  const queryClient = useQueryClient();
  const path = `/api/v1/plugin-installs/${plugin.id}`;
  const [tag, setTag] = useState(initialTag ?? "");
  const [prereleases, setPrereleases] = useState(false);
  // The newer releases only, as the route lists them, read when the sheet opens and read again only when it does.
  const releases = useQuery({
    queryKey: ["plugin-install-releases", plugin.id],
    queryFn: () => api<PluginReleases>("POST", `${path}/releases`),
    refetchOnWindowFocus: false,
    gcTime: 0,
    retry: false,
  });
  const newer = releases.data?.releases ?? [];
  const listed = installableReleases(newer, prereleases);
  const chosen = listed.some((r) => r.tag === tag)
    ? tag
    : (listed[0]?.tag ?? "");
  const body: PluginUpdateRequest = { tag: chosen };
  // The chosen version's preview, read at once: what it holds and what it adds to the old one.
  const preview = useQuery({
    queryKey: ["plugin-update-preview", plugin.id, chosen],
    queryFn: () => api<PluginPreview>("POST", `${path}/preview`, body),
    refetchOnWindowFocus: false,
    gcTime: 0,
    enabled: chosen !== "",
    retry: false,
  });
  const update = useMutation({
    mutationFn: () => {
      if (!preview.data) throw new Error("nothing is previewed");
      const body: PluginUpdateInstallRequest = {
        tag: preview.data.tag,
        sha256: preview.data.sha256,
      };
      return api<PluginInstall>("POST", `${path}/update`, body);
    },
    onSuccess: (installed) => {
      // The scanner lists the new folder once it is the same in two scans: the screen reads the list until the row
      // shows this version, and the sheet closes now.
      refetchPlugins(queryClient);
      onUpdated(installed.version);
    },
  });
  const releaseErrors = formErrors(releases.error, { repo: "server" });
  const previewErrors = formErrors(preview.error, { tag: "server" });
  const updateErrors = formErrors(update.error, { tag: "server" });
  return (
    <Form
      error={preview.error ?? update.error}
      focusFirst
      onSubmit={() => {
        if (preview.data) update.mutate();
      }}
    >
      <FormAlert
        message={
          releases.error
            ? (releaseErrors.field("repo") ?? formError(releases.error))
            : undefined
        }
      />
      {releases.data && (
        <>
          {listed.length > 0 && (
            <SelectField
              name="tag"
              label={t("plugins.update.version")}
              value={chosen}
              onChange={(value) => {
                setTag(value);
                update.reset();
              }}
              options={listed.map((r) => [
                r.tag,
                r.name === r.tag ? r.tag : `${r.tag} · ${r.name}`,
              ])}
              error={previewErrors.field("tag") ?? updateErrors.field("tag")}
            />
          )}
          {listed.length === 0 && newer.length === 0 && (
            <Text>{t("plugins.update.newest")}</Text>
          )}
          {newer.length > 0 && (
            <Group>
              <GroupRow
                label={t("plugins.update.prereleases")}
                toggle={{
                  checked: prereleases,
                  onChange: (show) => {
                    setPrereleases(show);
                    update.reset();
                  },
                }}
              />
            </Group>
          )}
        </>
      )}
      <FormAlert message={previewErrors.alert} />
      {preview.data && (
        <>
          {preview.data.added ? (
            <>
              <Text>{t("plugins.update.added")}</Text>
              <BulletList
                items={addedList(preview.data.added).map(([key, names]) =>
                  names ? `${t(key)}: ${names.join(", ")}` : t(key),
                )}
              />
            </>
          ) : (
            <Text>{t("plugins.page.update.nothingNew")}</Text>
          )}
          <ReleaseNotes notes={preview.data.notes} />
        </>
      )}
      {listed.length > 0 && (
        <>
          <FormAlert message={updateErrors.alert} />
          <Submit pending={update.isPending} blocked={!preview.data}>
            {t("plugins.page.update", { tag: chosen })}
          </Submit>
        </>
      )}
    </Form>
  );
}

/** A user replaces or removes the GitHub token of a plugin installed from one: empty removes it. */
export function TokenForm({ plugin }: { plugin: Plugin }) {
  const queryClient = useQueryClient();
  const path = `/api/v1/plugin-installs/${plugin.id}`;
  const [saved, setSaved] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const save = useMutation({
    mutationFn: (f: FormData) => {
      const body: PluginTokenRequest = {
        token: String(f.get("token") ?? ""),
        password: String(f.get("tokenPassword") ?? ""),
      };
      return api<void>("PUT", `${path}/token`, body);
    },
    onSuccess: async () => {
      form.current?.reset();
      setSaved(true);
      await refetchPlugins(queryClient);
    },
  });
  const errors = formErrors(save.error, { password: "server" });
  return (
    <Form
      error={save.error}
      onSubmit={(data, element) => {
        form.current = element;
        save.mutate(data);
      }}
    >
      <Text>
        {t(
          plugin.source.tokenSet
            ? "plugins.manage.token.set"
            : "plugins.manage.token.unset",
        )}
      </Text>
      <TextField
        name="token"
        type="password"
        autoComplete="new-password"
        label={t("plugins.manage.token.field")}
        hint={t("plugins.manage.token.hint")}
      />
      <TextField
        name="tokenPassword"
        type="password"
        label={t("plugins.manage.password")}
        autoComplete="current-password"
        required
        error={errors.field("password")}
      />
      {saved && <Text>{t("plugins.manage.token.saved")}</Text>}
      <FormAlert message={errors.alert} />
      <Submit pending={save.isPending}>{t("plugins.manage.token.save")}</Submit>
    </Form>
  );
}

/** A limit's input: empty is the plugin's own. */
const limitValue = (f: FormData, name: string) => {
  const v = String(f.get(name) ?? "").trim();
  return v === "" ? null : Number(v);
};

/** The limit that applies to one window, such as "75 a minute (yours)" or "25 a day (the plugin's)". */
const applies = (
  window: "minute" | "day",
  yours: number | null | undefined,
  own: number | null,
) =>
  t(yours != null ? "plugins.limits.yours" : "plugins.limits.own", {
    limit: t(`plugins.limits.${window}`, {
      n: String(yours ?? own ?? t("plugins.limits.none")),
    }),
  });

/**
 * A form of a plugin's settings: of all of them, of the limits of its outside services, or a user's own, which are
 * the ones the manifest declares perUser and have no limits. A secret is never shown: its field starts empty, and
 * stays as it is unless a new one is typed. Each limit's field holds the set number, or is empty, with the
 * plugin's own as its placeholder, for the plugin's own; a line says which applies now.
 */
export function SettingsForm({
  plugin,
  mode,
  onDone,
}: {
  plugin: Plugin;
  mode: "settings" | "limits" | "mine";
  onDone: () => void;
}) {
  const queryClient = useQueryClient();
  const path =
    mode === "mine"
      ? `/api/v1/plugins/${plugin.id}/my-settings`
      : `/api/v1/plugins/${plugin.id}/settings`;
  const current = useQuery({
    queryKey: ["plugins", "settings", path],
    queryFn: () => api<PluginSettings>("GET", path),
  });
  const save = useMutation({
    mutationFn: (f: FormData) => {
      const settings: Record<string, string> = {};
      const overrides: Record<string, ProviderLimits | null> = {};
      for (const s of current.data?.settings ?? []) {
        const v = String(f.get(`setting-${s.key}`) ?? "");
        if (!s.secret || v !== "") settings[s.key] = v;
      }
      for (const p of current.data?.providers ?? []) {
        // Both empty removes the override.
        overrides[p.name] = {
          perMinute: limitValue(f, `limit-${p.name}-perMinute`),
          perDay: limitValue(f, `limit-${p.name}-perDay`),
        };
      }
      // Settings and my settings send no limits; limits send no settings.
      const body: Partial<PluginSettingsUpdate> =
        mode === "limits" ? { limits: overrides } : { settings };
      return api<PluginSettings>("PUT", path, body);
    },
    onSuccess: async (saved) => {
      queryClient.setQueryData(["plugins", "settings", path], saved);
      await refetchPlugins(queryClient);
      onDone();
    },
  });
  if (!current.data)
    return current.isError ? (
      <FormAlert message={formError(current.error)} />
    ) : null;
  const shown: Record<string, FieldMessage> = Object.fromEntries(
    current.data.settings.map((s): [string, FieldMessage] => [
      `settings.${s.key}`,
      "plugins.setting.invalid",
    ]),
  );
  const errors = formErrors(save.error, shown);
  return (
    <Form onSubmit={(data) => save.mutate(data)}>
      {mode !== "limits" &&
        current.data.settings.map((s) => (
          <TextField
            key={s.key}
            name={`setting-${s.key}`}
            label={s.label}
            type={s.secret ? "password" : "text"}
            // A browser must not fill in the user's own password.
            autoComplete={s.secret ? "new-password" : "off"}
            defaultValue={s.value ?? ""}
            required={s.required && !(s.secret && s.set)}
            hint={
              [
                s.required && t("plugins.setting.required"),
                s.secret &&
                  t(s.set ? "plugins.setting.set" : "plugins.setting.unset"),
              ]
                .filter(Boolean)
                .join(" ") || undefined
            }
            error={errors.field(`settings.${s.key}`)}
          />
        ))}
      {mode === "limits" &&
        current.data.providers.map((p) => {
          const own = (n: number | null) =>
            String(n ?? t("plugins.limits.none"));
          return (
            <FieldGroup
              key={p.name}
              title={p.name}
              note={t("plugins.limits.now", {
                minute: applies(
                  "minute",
                  p.override?.perMinute,
                  p.default.perMinute,
                ),
                day: applies("day", p.override?.perDay, p.default.perDay),
              })}
            >
              <TextField
                name={`limit-${p.name}-perMinute`}
                label={t("plugins.limits.perMinute")}
                type="number"
                inputMode="numeric"
                min={1}
                step={1}
                placeholder={own(p.default.perMinute)}
                defaultValue={p.override?.perMinute?.toString() ?? ""}
              />
              <TextField
                name={`limit-${p.name}-perDay`}
                label={t("plugins.limits.perDay")}
                type="number"
                inputMode="numeric"
                min={1}
                step={1}
                placeholder={own(p.default.perDay)}
                defaultValue={p.override?.perDay?.toString() ?? ""}
              />
            </FieldGroup>
          );
        })}
      <FormAlert message={errors.alert} />
      <Submit pending={save.isPending}>{t("form.save")}</Submit>
    </Form>
  );
}

/**
 * A user removes a plugin installed from GitHub, optionally with its data: the count of what goes, its id typed to
 * confirm that, and the user's password. It is mounted only while it is open.
 */
export function RemoveSheet({
  plugin,
  onClose,
  onRemoved,
}: {
  plugin: Plugin;
  onClose: () => void;
  onRemoved: () => void;
}) {
  const queryClient = useQueryClient();
  const path = `/api/v1/plugin-installs/${plugin.id}`;
  const [deleteData, setDeleteData] = useState(false);
  const data = useQuery({
    queryKey: ["plugin-install-data", plugin.id],
    queryFn: () => api<PluginData>("GET", `${path}/data`),
    enabled: deleteData,
  });
  const remove = useMutation({
    mutationFn: (f: FormData) => {
      const body: PluginRemoveRequest = {
        password: String(f.get("password") ?? ""),
        deleteData: deleteData,
        confirmId: String(f.get("confirmId") ?? ""),
      };
      return api<void>("DELETE", path, body);
    },
    onSuccess: () => {
      refetchPlugins(queryClient);
      onRemoved();
    },
  });
  const errors = formErrors(remove.error, {
    confirmId: "server",
    password: "server",
  });
  const dataErrors = formErrors(data.error, {});
  return (
    <ConfirmSheet
      title={t("plugins.page.remove.title", {
        name: plugin.name ?? plugin.id,
      })}
      line={t("plugins.manage.remove.line")}
      open
      onClose={onClose}
      onConfirm={(form) => remove.mutate(form)}
      pending={remove.isPending}
      confirmLabel={t("plugins.manage.remove.submit")}
      passwordLabel={t("plugins.manage.password")}
      error={errors.field("password")}
      alert={errors.alert}
      failure={remove.error}
    >
      <Group>
        <GroupRow
          label={t("plugins.manage.remove.data")}
          toggle={{ checked: deleteData, onChange: setDeleteData }}
        />
      </Group>
      {deleteData && (
        <>
          {data.data && (
            <Text>
              {t("plugins.manage.remove.count", {
                documents: String(data.data.documents),
                owners: String(data.data.owners),
                sharedDocuments: String(data.data.sharedDocuments),
                settings: String(data.data.settings),
                enablings: String(data.data.enablings),
              })}
            </Text>
          )}
          <FormAlert message={dataErrors.alert} />
          <TextField
            name="confirmId"
            autoComplete="off"
            label={t("plugins.manage.remove.confirmId", { id: plugin.id })}
            error={errors.field("confirmId")}
          />
        </>
      )}
    </ConfirmSheet>
  );
}
