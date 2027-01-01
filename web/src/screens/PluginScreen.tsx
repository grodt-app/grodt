import { Button, Inline, Text } from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { t } from "../messages";
import { PluginFrame } from "../PluginView";
import { pluginUIQuery } from "../queries";
import { NotFound } from "./NotFound";

/** An entry's view is called with no parameters; one object, so that its frame's query stays the same. */
const noParams: Record<string, string> = {};

/**
 * The screen of a plugin's navigation entry, at /plugins/{pluginId}/{entry}: in its page chrome, headed
 * by the entry's label unless its first node is a PageHeader, called with no parameters. An entry that is not one of
 * the plugins the user enabled, unknown or disabled, is not found.
 */
export function PluginScreen({
  pluginId,
  entry,
}: {
  pluginId: string;
  entry: string;
}) {
  const ui = useQuery(pluginUIQuery);
  if (ui.isPending) return null; // short, and the shell's tabs ask the same
  if (ui.isError)
    return (
      <Inline gap="base" justify="between">
        <Text tone="danger">{t("section.error")}</Text>
        <Button onPress={() => ui.refetch()}>{t("section.retry")}</Button>
      </Inline>
    );
  const e = ui.data.navigation.find(
    (n) => n.pluginId === pluginId && n.entry === entry,
  );
  if (!e) return <NotFound />;
  return (
    <PluginFrame
      key={e.view}
      chrome="page"
      title={e.label}
      pluginId={e.pluginId}
      plugin={e.plugin}
      view={e.view}
      params={noParams}
    />
  );
}
