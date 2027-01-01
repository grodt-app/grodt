import {
  Button,
  ChoiceList,
  FormAlert,
  Group,
  GroupRow,
  Sheet,
  SheetPage,
  Stack,
  Text,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api";
import type { JobRun } from "../../api.gen";
import { formErrors } from "../../formErrors";
import { t } from "../../messages";
import { screenQuery } from "../../queries";
import {
  backupsKey,
  joinNames,
  locationIcon,
  stateLabel,
  usable,
  useBackupsScreen,
} from "./shared";

/**
 * Back up now: the locations automatic backups go to, or a choice of some of them for this run only. A run that the
 * server refuses says why in the sheet.
 */
export function BackUpNowSheet({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const screen = useBackupsScreen();
  const queryClient = useQueryClient();
  const [page, setPage] = useState<"first" | "choose">("first");
  const [chosen, setChosen] = useState<string[]>([]);
  const close = () => {
    setPage("first");
    setChosen([]);
    run.reset();
    onClose();
  };
  const run = useMutation({
    mutationFn: (locations: string[]) =>
      api<JobRun>("POST", "/api/v1/backup/run", { locations }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: backupsKey });
      queryClient.invalidateQueries({ queryKey: screenQuery("jobs").queryKey });
      close();
    },
  });
  const s = screen.data;
  if (!s) return null;
  const on = s.locations.filter((l) => l.on && usable(l, s));
  const alert = formErrors(run.error, {}).alert;
  return (
    <Sheet
      title={
        page === "choose" ? t("backups.now.choose") : t("backups.backUpNow")
      }
      open={open}
      onClose={close}
      onBack={page === "choose" ? () => setPage("first") : undefined}
    >
      <SheetPage>
        {page === "first" ? (
          <Stack gap="md">
            <ChoiceList
              choices={[
                {
                  id: "automatic",
                  title: t("backups.now.automatic"),
                  detail: joinNames(on.map((l) => l.name)),
                  avatar: <Tile icon="repeat" />,
                  onPress: () => run.mutate([]),
                },
                {
                  id: "choose",
                  title: t("backups.now.choose"),
                  detail: t("backups.now.chooseDetail"),
                  avatar: <Tile icon="hand" />,
                  onPress: () => setPage("choose"),
                },
              ]}
            />
            <FormAlert message={alert} />
          </Stack>
        ) : (
          <Stack gap="md">
            <Group>
              {s.locations
                .filter((l) => l.on)
                .map((l) => {
                  const lets = usable(l, s) && l.state === "ready";
                  return (
                    <GroupRow
                      key={l.id}
                      label={l.name}
                      avatar={<Tile icon={locationIcon(l)} size="small" />}
                      hint={
                        !usable(l, s)
                          ? t("backups.location.needsPassphrase")
                          : l.state !== "ready"
                            ? stateLabel(l.state)
                            : undefined
                      }
                      toggle={{
                        checked: chosen.includes(l.id),
                        onChange: (checked) =>
                          setChosen((ids) =>
                            checked
                              ? [...ids.filter((id) => id !== l.id), l.id]
                              : ids.filter((id) => id !== l.id),
                          ),
                        disabled: !lets,
                      }}
                    />
                  );
                })}
            </Group>
            <Text>{t("backups.now.note")}</Text>
            <FormAlert message={alert} />
            <Button
              disabled={chosen.length === 0}
              pending={run.isPending}
              onPress={() => run.mutate(chosen)}
            >
              {t("backups.now.run")}
            </Button>
          </Stack>
        )}
      </SheetPage>
    </Sheet>
  );
}
