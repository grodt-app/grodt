import {
  Badge,
  FormAlert,
  List,
  PageHeader,
  Section,
  Text,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import type { JobRun, JobsScreen as Screen } from "../api.gen";
import { formError } from "../formErrors";
import { type MessageKey, t } from "../messages";
import { screenQuery } from "../queries";
import { settingsTrail } from "../trails";

/**
 * Settings → Data and jobs: how fresh the stored data is (the latest exchange rate date, and per kind the oldest last
 * price of the instruments the user holds and those that need a symbol), and every job the user may see (the system
 * jobs, and the user's own owner jobs), with its schedule, next run, state, last result and its
 * summary or error, and "Run now". One request, formatted by the server; asked again each second while a run is busy.
 */
export function JobsScreen() {
  const screen = useQuery({
    ...screenQuery<Screen>("jobs"),
    refetchInterval: (q) => (q.state.data?.busy ? 1000 : false),
  });
  const queryClient = useQueryClient();
  const run = useMutation({
    mutationFn: (id: string) => api<JobRun>("POST", `/api/v1/jobs/${id}/run`),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: screenQuery("jobs").queryKey }),
  });
  const s = screen.data;
  const state = screen.isPending
    ? "loading"
    : screen.isError
      ? "error"
      : "ready";
  return (
    <>
      <PageHeader trail={settingsTrail()} title={t("jobs.title")} />
      <Section
        title={t("jobs.data")}
        state={state}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
        framed={false}
      >
        {s?.data.map((l) => (
          <Text key={l.text} tone={l.error ? "danger" : "muted"}>
            {l.text}
          </Text>
        ))}
      </Section>
      <Section
        title={t("jobs.list")}
        state={s?.jobs.length === 0 ? "empty" : state}
        errorLine={t("section.error")}
        onRetry={() => screen.refetch()}
        emptyLine={t("jobs.empty")}
      >
        <List
          items={(s?.jobs ?? []).map((j) => ({
            id: j.id,
            title: j.id,
            detail: t(
              j.scope === "system" ? "jobs.scope.system" : "jobs.scope.owner",
            ),
            badge: <Badge>{t(`jobs.state.${j.state}` as MessageKey)}</Badge>,
            note: j.note,
            error: j.error ?? undefined,
            action: {
              label: t("jobs.runNow"),
              accessibleLabel: `${t("jobs.runNow")} ${j.id}`,
              onPress: () => run.mutate(j.id),
              disabled: run.isPending,
            },
          }))}
        />
        <FormAlert message={run.error ? formError(run.error) : undefined} />
      </Section>
    </>
  );
}
