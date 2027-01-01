import {
  Button,
  CodeBox,
  FormAlert,
  Inline,
  Link,
  Notice,
  PageHeader,
  Section,
  Spinner,
  Stack,
  Text,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import type { ServerUpdate } from "../api.gen";
import { formError } from "../formErrors";
import { t } from "../messages";
import { settingsTrail } from "../trails";
import { versionStatus } from "./versionStatus";
import { afterPoll } from "./versionWait";

/**
 * Settings → Version: this Grodt's version, a newer release when there is one, and updating to it. Without the updater,
 * or under Docker Compose, the screen shows the line that updates Grodt on the server instead. After an update starts,
 * the screen polls until Grodt is back on a new version (then it reloads onto the new web app), or gives up waiting.
 */
export function VersionScreen() {
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: ["server-update"],
    queryFn: () => api<ServerUpdate>("GET", "/api/v1/server/update"),
  });
  const data = query.data;
  const [waiting, setWaiting] = useState<{
    from: string;
    tag: string;
    since: number;
  } | null>(null);
  const [timedOut, setTimedOut] = useState(false);
  const check = useMutation({
    mutationFn: () => api<ServerUpdate>("POST", "/api/v1/server/update/check"),
    onSuccess: (answer) => {
      queryClient.setQueryData(["server-update"], answer);
      if (!answer.updating) setTimedOut(false);
    },
  });
  const update = useMutation({
    mutationFn: () => api<ServerUpdate>("POST", "/api/v1/server/update"),
    onSuccess: (answer) => {
      queryClient.setQueryData(["server-update"], answer);
      setTimedOut(false);
      setWaiting({
        from: answer.running,
        tag: answer.latest?.tag ?? "",
        since: Date.now(),
      });
    },
  });
  useEffect(() => {
    if (!waiting) return;
    const tick = async () => {
      let answer: ServerUpdate | undefined;
      try {
        answer = await api<ServerUpdate>("GET", "/api/v1/server/update");
      } catch {
        answer = undefined; // Grodt is down for the update; keep waiting.
      }
      const decision = afterPoll(
        waiting.from,
        answer,
        Date.now() - waiting.since,
      );
      if (answer && !answer.updating) setTimedOut(false);
      if (decision === "reload") {
        window.location.reload();
        return;
      }
      if (decision === "timeout") {
        setTimedOut(true);
        setWaiting(null);
        return;
      }
      if (answer) queryClient.setQueryData(["server-update"], answer);
      if (decision === "show") setWaiting(null);
    };
    const polling = setInterval(() => {
      void tick();
    }, 2000);
    return () => clearInterval(polling);
  }, [waiting, queryClient]);

  const state = query.isPending ? "loading" : query.isError ? "error" : "ready";
  const busy = waiting !== null || data?.updating === true;
  const tag = waiting?.tag ?? data?.latest?.tag ?? "";
  const opened = useRef(false);
  useEffect(() => {
    if (opened.current) return;
    if (!data || data.mode !== "updater" || busy) return;
    opened.current = true;
    check.mutate();
  }, [data, busy, check.mutate]);
  const status =
    data &&
    versionStatus(data, { busy, checking: check.isPending, timedOut, tag });
  const mutationError = check.error ?? update.error;
  return (
    <>
      <PageHeader
        trail={settingsTrail()}
        title={t("version.title")}
        line={data?.running}
      />
      <Section
        state={state}
        errorLine={t("section.error")}
        onRetry={() => query.refetch()}
        framed={false}
      >
        {data && data.mode === "off" && (
          <Stack gap="md">
            <Text>{t("version.off")}</Text>
            <CodeBox
              label={t("version.command")}
              text={data.command}
              copyLabel={t("version.copy")}
              copiedLabel={t("version.copied")}
              copyFailedLabel={t("version.copyFailed")}
            />
          </Stack>
        )}
        {data && data.mode === "compose" && (
          <Stack gap="md">
            <Text>{t("version.compose")}</Text>
            <CodeBox
              label={t("version.command")}
              text={data.command}
              copyLabel={t("version.copy")}
              copiedLabel={t("version.copied")}
              copyFailedLabel={t("version.copyFailed")}
            />
          </Stack>
        )}
        {data && data.mode === "updater" && status && (
          <Stack gap="md">
            <Inline justify="between" align="center" gap="md">
              <Stack gap="xs">
                <Text variant="title">{status.headline}</Text>
                {status.under.kind === "muted" && (
                  <Text tone="muted">{status.under.text}</Text>
                )}
                {status.under.kind === "whatsNew" && (
                  <Link external to={status.under.url}>
                    {t("version.whatsNew")}
                  </Link>
                )}
              </Stack>
              {status.slot === "spinner" && (
                <Spinner label={t("section.loading")} />
              )}
              {status.slot === "update" && (
                <Button
                  variant="action"
                  pending={update.isPending}
                  onPress={() => update.mutate()}
                >
                  {t("version.restart")}
                </Button>
              )}
              {status.slot === "retry" && (
                <Button variant="secondary" onPress={() => check.mutate()}>
                  {t("version.retry")}
                </Button>
              )}
            </Inline>
            {data.last &&
              (data.last.outcome === "rolled_back" ||
                data.last.outcome === "failed") && (
                <Stack gap="sm">
                  <Notice tone="error">{data.last.message}</Notice>
                  {data.last.logs !== "" && (
                    <CodeBox
                      label={t("version.logs")}
                      text={data.last.logs}
                      copyLabel={t("version.copy")}
                      copiedLabel={t("version.copied")}
                      copyFailedLabel={t("version.copyFailed")}
                    />
                  )}
                </Stack>
              )}
            <FormAlert
              message={mutationError ? formError(mutationError) : undefined}
            />
          </Stack>
        )}
      </Section>
    </>
  );
}
