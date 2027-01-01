import {
  Button,
  FormAlert,
  Group,
  GroupRow,
  PageHeader,
  Section,
  Sheet,
  SheetPage,
  Stack,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useState } from "react";
import { api } from "../../api";
import type {
  PluginPreview as PluginPreviewAnswer,
  PluginPreviewRequest,
  PluginReleases,
  PluginRepoRequest,
} from "../../api.gen";
import { formError } from "../../formErrors";
import { t } from "../../messages";
import { refetchPlugins } from "../../queries";
import { navigate } from "../../router";
import { underPlugins } from "../../trails";
import { browserIo, installPreviewed } from "../pluginInstalls";
import { newestStable, tokenFor } from "./directory";
import { usePluginList } from "./list";
import { addedList, installableReleases, ReleaseNotes } from "./sheets";

/**
 * A plugin's page before it is installed: what it is, what it adds, its version and its release
 * notes, and a wide Install button.
 */
export function PluginPreview({ repo }: { repo: string }) {
  const token = tokenFor(repo);
  const queryClient = useQueryClient();
  const [tag, setTag] = useState("");
  const [showPre, setShowPre] = useState(false);
  const [versionsOpen, setVersionsOpen] = useState(false);
  const { items, setAwaiting } = usePluginList();
  const releases = useQuery({
    queryKey: ["plugin-releases", repo],
    queryFn: () => {
      const body: PluginRepoRequest = { repo, token };
      return api<PluginReleases>(
        "POST",
        "/api/v1/plugin-installs/releases",
        body,
      );
    },
    retry: false,
  });
  const releaseList = releases.data?.releases ?? [];
  const newest = newestStable(releaseList);
  const initialTag = newest?.tag ?? releaseList[0]?.tag ?? "";
  useEffect(() => {
    if (tag === "" && initialTag !== "") setTag(initialTag);
  }, [tag, initialTag]);
  const preview = useQuery({
    queryKey: ["plugin-preview", repo, tag],
    queryFn: () => {
      const body: PluginPreviewRequest = { repo, tag, token };
      return api<PluginPreviewAnswer>(
        "POST",
        "/api/v1/plugin-installs/preview",
        body,
      );
    },
    enabled: tag !== "",
    retry: false,
  });
  const previewData = preview.data;
  const installed = items.find(
    (p) =>
      (p.source.repo ?? "").toLowerCase() === repo.toLowerCase() ||
      (previewData !== undefined && p.id === previewData.id),
  );
  const installedId = installed?.id;
  useEffect(() => {
    if (installedId !== undefined)
      navigate(`/settings/plugins/${encodeURIComponent(installedId)}`, true);
  }, [installedId]);
  const install = useMutation({
    mutationFn: () => {
      if (!previewData) throw new Error("nothing is previewed");
      return installPreviewed(browserIo, previewData, token);
    },
    onSuccess: ({ id }) => {
      setAwaiting({ kind: "installed", id });
      refetchPlugins(queryClient);
      navigate(`/settings/plugins/${encodeURIComponent(id)}`, true);
    },
  });
  const owner = repo.split("/")[0];
  let content: ReactNode;
  if (releases.isPending) {
    content = <Section state="loading" />;
  } else if (releases.error) {
    content = (
      <Section
        state="error"
        errorLine={formError(releases.error)}
        onRetry={() => releases.refetch()}
      />
    );
  } else if (releaseList.length === 0) {
    content = <Text>{t("plugins.install.none")}</Text>;
  } else if (tag === "" || preview.isPending) {
    content = <Section state="loading" />;
  } else if (preview.error) {
    content = (
      <Section
        state="error"
        errorLine={formError(preview.error)}
        onRetry={() => preview.refetch()}
      />
    );
  } else if (previewData) {
    const added = addedList(previewData.asks);
    content = (
      <>
        <Stack gap="md">
          <Text tone="muted">{previewData.description}</Text>
          <Button
            variant="primary"
            wide
            pending={install.isPending}
            onPress={() => install.mutate()}
          >
            {t("plugins.add.install")}
          </Button>
          <FormAlert
            message={install.error ? formError(install.error) : undefined}
          />
        </Stack>
        <Group title={t("plugins.page.adds")}>
          {added.length > 0 ? (
            added.map(([key, names]) => (
              <GroupRow
                key={key}
                label={t(key)}
                value={names?.join(", ") ?? ""}
              />
            ))
          ) : (
            <GroupRow label={t("plugins.install.asksNothing")} value="" />
          )}
        </Group>
        <Group title={t("plugins.page.about")}>
          <GroupRow
            label={t("plugins.page.version")}
            value={
              tag === newest?.tag ? `${tag} (${t("plugins.add.newest")})` : tag
            }
            onPress={() => setVersionsOpen(true)}
          />
          <GroupRow
            label={t("plugins.page.from")}
            value={t("plugins.page.from.github", { repo })}
          />
          <GroupRow
            label={t("plugins.page.for")}
            value={t(
              previewData.installation
                ? "plugins.page.for.everyone"
                : "plugins.page.for.each",
            )}
          />
        </Group>
        <ReleaseNotes notes={previewData.notes} />
      </>
    );
  }
  return (
    <>
      <PageHeader
        trail={[
          ...underPlugins(),
          { label: t("plugins.add.title"), to: "/settings/plugins/add" },
        ]}
        avatar={<Tile icon="puzzle" />}
        title={previewData?.name ?? repo}
        line={
          previewData
            ? t("plugins.add.by", {
                owner,
                version: previewData.version,
              })
            : undefined
        }
      />
      {content}
      <Sheet
        title={t("plugins.page.version")}
        open={versionsOpen}
        onClose={() => setVersionsOpen(false)}
      >
        <SheetPage>
          <Group>
            {installableReleases(releaseList, showPre).map((r) => (
              <GroupRow
                key={r.tag}
                label={r.tag}
                hint={r.name !== r.tag ? r.name : undefined}
                tick={{
                  selected: tag === r.tag,
                  onSelect: () => {
                    setTag(r.tag);
                    setVersionsOpen(false);
                  },
                }}
              />
            ))}
          </Group>
          <Group>
            <GroupRow
              label={t("plugins.install.prereleases")}
              toggle={{
                checked: showPre,
                onChange: setShowPre,
              }}
            />
          </Group>
        </SheetPage>
      </Sheet>
    </>
  );
}
