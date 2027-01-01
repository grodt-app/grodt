import {
  Badge,
  FormAlert,
  List,
  PageHeader,
  Section,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { formErrors } from "../formErrors";
import { type MessageKey, t } from "../messages";
import { refetchPlugins } from "../queries";
import { navigate } from "../router";
import { underSettings } from "../trails";
import { browserIo, runUpdateCheck } from "./pluginInstalls";
import { usePluginList } from "./plugins/list";

/**
 * The plugins in the server's plugin folder, each with its status, and each opening its own page, where its actions
 * and settings are. A user adds one from the plugin directory, and checks for updates, here.
 */
export function PluginsScreen() {
  const { plugins, items } = usePluginList();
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
        addLabel={t("plugins.browse")}
        onAdd={() => navigate("/settings/plugins/add")}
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
    </>
  );
}
