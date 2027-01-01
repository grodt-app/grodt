import {
  Badge,
  BulletList,
  Button,
  Form,
  FormAlert,
  Group,
  GroupRow,
  Heading,
  List,
  PageHeader,
  Section,
  SelectField,
  Sheet,
  Submit,
  Text,
  TextField,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api";
import type {
  PluginInstall,
  PluginInstallRequest,
  PluginPreview,
  PluginPreviewRequest,
  PluginReleases,
  PluginRepoRequest,
} from "../api.gen";
import { formErrors } from "../formErrors";
import { type MessageKey, t } from "../messages";
import { refetchPlugins } from "../queries";
import { underSettings } from "../trails";
import { browserIo, runUpdateCheck } from "./pluginInstalls";
import { usePluginList } from "./plugins/list";
import { addedList, installableReleases, ReleaseNotes } from "./plugins/sheets";

/**
 * The plugins in the server's plugin folder, each with its status, and each opening its own page, where its actions
 * and settings are. A user installs one from GitHub, and checks for updates, here.
 */
export function PluginsScreen() {
  const [installing, setInstalling] = useState(false);
  const { plugins, items, setAwaiting } = usePluginList();
  const queryClient = useQueryClient();
  // The daily updates check, run now: the plugin list is read again each second until the run is no longer running,
  // and once more after it, so that an update the job found shows at once.
  const check = useMutation({
    mutationFn: () =>
      runUpdateCheck(browserIo, () => refetchPlugins(queryClient)),
    onSettled: () => refetchPlugins(queryClient),
  });
  return (
    <>
      <PageHeader
        trail={underSettings()}
        title={t("plugins.title")}
        menu={[
          {
            label: t(
              check.isPending
                ? "plugins.update.checking"
                : "plugins.update.check",
            ),
            onSelect: () => {
              if (!check.isPending) check.mutate();
            },
          },
        ]}
      />
      <Section
        title={t("plugins.installed")}
        state={
          plugins.isPending
            ? "loading"
            : plugins.isError
              ? "error"
              : items.length === 0
                ? "empty"
                : "ready"
        }
        errorLine={t("section.error")}
        onRetry={() => plugins.refetch()}
        emptyLine={t("plugins.empty")}
        addLabel={t("plugins.install")}
        onAdd={() => setInstalling(true)}
      >
        <List
          items={items.map((p) => ({
            id: p.id,
            avatar: <Tile icon="puzzle" />,
            title: p.name ?? p.id,
            detail: t(`plugins.status.${p.status}` as MessageKey),
            badge: p.source.latestTag ? (
              <Badge>{t("plugins.update.badge")}</Badge>
            ) : undefined,
            muted: p.status === "disabled",
            to: `/settings/plugins/${encodeURIComponent(p.id)}`,
          }))}
        />
      </Section>
      <FormAlert message={formErrors(check.error, {}).alert} />
      <Sheet
        title={t("plugins.install.title")}
        open={installing}
        onClose={() => setInstalling(false)}
      >
        {installing && (
          <InstallForm
            onInstalled={(id) => {
              setAwaiting({ kind: "installed", id });
              setInstalling(false);
            }}
          />
        )}
      </Sheet>
    </>
  );
}

/**
 * A user installs a plugin from a github.com release: the repository and, for a private one, a token, then
 * its version, then a preview of what the plugin is and asks for and its notes, with the user's password. Each stage
 * stays above the next, and changing a field forgets what was read after it.
 */
function InstallForm({ onInstalled }: { onInstalled: (id: string) => void }) {
  const queryClient = useQueryClient();
  const [repo, setRepo] = useState("");
  const [token, setToken] = useState("");
  const [releases, setReleases] = useState<PluginReleases | null>(null);
  const [tag, setTag] = useState("");
  const [prereleases, setPrereleases] = useState(false);
  const [preview, setPreview] = useState<PluginPreview | null>(null);
  const find = useMutation({
    mutationFn: () => {
      const body: PluginRepoRequest = { repo, token };
      return api<PluginReleases>(
        "POST",
        "/api/v1/plugin-installs/releases",
        body,
      );
    },
    onSuccess: (found) => {
      setReleases(found);
      setTag(installableReleases(found.releases, prereleases)[0]?.tag ?? "");
      setPreview(null);
    },
  });
  const previewRelease = useMutation({
    mutationFn: () => {
      const body: PluginPreviewRequest = { repo, tag, token };
      return api<PluginPreview>(
        "POST",
        "/api/v1/plugin-installs/preview",
        body,
      );
    },
    onSuccess: setPreview,
  });
  const install = useMutation({
    mutationFn: (password: string) => {
      if (!preview) throw new Error("nothing is previewed");
      const body: PluginInstallRequest = {
        repo,
        tag,
        token,
        sha256: preview.sha256,
        password,
      };
      return api<PluginInstall>("POST", "/api/v1/plugin-installs", body);
    },
    onSuccess: (installed) => {
      onInstalled(installed.id);
      refetchPlugins(queryClient);
    },
  });
  // Another repository or token, or another version, makes the preview stale.
  const forgetPreview = () => {
    setPreview(null);
    previewRelease.reset();
    install.reset();
  };
  const forgetReleases = () => {
    setReleases(null);
    setTag("");
    forgetPreview();
    find.reset();
  };
  const err = install.error;
  const findErrors = formErrors(find.error, {
    repo: "server",
    token: "server",
  });
  const previewErrors = formErrors(previewRelease.error, {
    repo: "server",
    tag: "server",
  });
  const installErrors = formErrors(err, {
    password: "server",
    tag: "server",
  });
  const listed = installableReleases(releases?.releases ?? [], prereleases);
  return (
    <Form
      error={find.error ?? previewRelease.error ?? install.error}
      focusFirst
      onSubmit={(data) => {
        if (preview) install.mutate(String(data.get("password") ?? ""));
        else if (releases) previewRelease.mutate();
        else find.mutate();
      }}
    >
      <TextField
        name="repo"
        label={t("plugins.install.repo")}
        hint={t("plugins.install.repo.hint")}
        autoComplete="off"
        value={repo}
        onChange={(value) => {
          setRepo(value);
          forgetReleases();
        }}
        error={findErrors.field("repo") ?? previewErrors.field("repo")}
      />
      <TextField
        name="token"
        type="password"
        autoComplete="new-password"
        label={t("plugins.install.token")}
        hint={t("plugins.install.token.hint")}
        value={token}
        onChange={(value) => {
          setToken(value);
          forgetReleases();
        }}
      />
      <Button
        variant="action"
        disabled={find.isPending}
        onPress={() => find.mutate()}
      >
        {t("plugins.install.find")}
      </Button>
      <FormAlert message={findErrors.alert} />
      {releases && (
        <>
          {listed.length > 0 ? (
            <SelectField
              name="tag"
              label={t("plugins.install.version")}
              value={tag}
              onChange={(value) => {
                setTag(value);
                forgetPreview();
              }}
              options={listed.map((r) => [
                r.tag,
                r.name === r.tag ? r.tag : `${r.tag} · ${r.name}`,
              ])}
              error={previewErrors.field("tag") ?? installErrors.field("tag")}
            />
          ) : (
            <Text>{t("plugins.install.none")}</Text>
          )}
          <Group>
            <GroupRow
              label={t("plugins.install.prereleases")}
              toggle={{
                checked: prereleases,
                onChange: (show) => {
                  setPrereleases(show);
                  const choices = installableReleases(releases.releases, show);
                  if (!choices.some((r) => r.tag === tag))
                    setTag(choices[0]?.tag ?? "");
                  forgetPreview();
                },
              }}
            />
          </Group>
          {listed.length > 0 && (
            <>
              <Button
                variant="action"
                disabled={previewRelease.isPending}
                onPress={() => previewRelease.mutate()}
              >
                {t("plugins.install.preview")}
              </Button>
              <FormAlert message={previewErrors.alert} />
            </>
          )}
        </>
      )}
      {preview && (
        <>
          <Heading level={3}>{preview.name}</Heading>
          <Text>{`${preview.id} · ${preview.version}`}</Text>
          <Text>{preview.description}</Text>
          {preview.installation ? (
            <Text>{t("plugins.installation")}</Text>
          ) : (
            <Text>{t("plugins.install.perUser")}</Text>
          )}
          <Text>{t("plugins.install.asks")}</Text>
          {addedList(preview.asks).length > 0 ? (
            <BulletList
              items={addedList(preview.asks).map(([key, names]) =>
                names ? `${t(key)}: ${names.join(", ")}` : t(key),
              )}
            />
          ) : (
            <Text>{t("plugins.install.asksNothing")}</Text>
          )}
          <ReleaseNotes notes={preview.notes} />
          <TextField
            name="password"
            type="password"
            label={t("plugins.install.password")}
            hint={t("plugins.install.password.hint")}
            autoComplete="current-password"
            required
            error={installErrors.field("password")}
          />
          <FormAlert message={installErrors.alert} />
          <Submit pending={install.isPending}>
            {t("plugins.install.submit")}
          </Submit>
        </>
      )}
    </Form>
  );
}
