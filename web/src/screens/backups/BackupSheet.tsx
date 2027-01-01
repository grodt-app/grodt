import {
  Button,
  Form,
  FormAlert,
  Group,
  GroupRow,
  Sheet,
  SheetPage,
  Stack,
  Submit,
  Text,
  TextField,
  Tile,
} from "@grodt/piggybank";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { apiBlob } from "../../api";
import type { BackupItem, BackupsScreen } from "../../api.gen";
import { saveBlob } from "../../download";
import { formErrors } from "../../formErrors";
import { t } from "../../messages";
import { locationIcon } from "./shared";

/**
 * A backup's details: its type, size, seal, file and the locations that hold it, and its download from the local
 * folder with the user's own password.
 */
export function BackupSheet({
  backup,
  screen,
  open,
  onClose,
}: {
  backup: BackupItem | null;
  screen: BackupsScreen;
  open: boolean;
  onClose: () => void;
}) {
  const [page, setPage] = useState<"details" | "download">("details");
  const download = useMutation({
    mutationFn: ({ name, password }: { name: string; password: string }) =>
      apiBlob("/api/v1/backup/download", { name, password }),
    onSuccess: (blob) => {
      if (backup) saveBlob(blob, backup.name);
      close();
    },
  });
  const close = () => {
    setPage("details");
    download.reset();
    onClose();
  };
  if (!backup) return null;
  const errors = formErrors(download.error, {
    password: "backups.passphrase.password.wrong",
  });
  const type =
    backup.version !== null
      ? t("backups.backup.type.before", { version: backup.version })
      : t(
          backup.kind === "manual"
            ? "backups.backup.type.manual"
            : "backups.backup.type.automatic",
        );
  return (
    <Sheet
      title={backup.time}
      open={open}
      onClose={close}
      onBack={page === "download" ? () => setPage("details") : undefined}
    >
      <SheetPage>
        {page === "details" ? (
          <Stack gap="md">
            <Group>
              <GroupRow label={t("backups.backup.type")} value={type} />
              <GroupRow label={t("backups.backup.size")} value={backup.size} />
              <GroupRow
                label={t("backups.backup.sealed")}
                value={t(
                  backup.sealed
                    ? "backups.backup.sealed.yes"
                    : "backups.backup.sealed.no",
                )}
              />
              <GroupRow label={t("backups.backup.file")} value={backup.name} />
            </Group>
            <Group title={t("backups.backup.storedIn")}>
              {backup.locations.map((id) => {
                const location = screen.locations.find((l) => l.id === id);
                return (
                  <GroupRow
                    key={id}
                    label={location?.name ?? id}
                    avatar={
                      location ? (
                        <Tile icon={locationIcon(location)} size="small" />
                      ) : undefined
                    }
                    value=""
                  />
                );
              })}
            </Group>
            {backup.locations.includes("local") ? (
              backup.sealed || !screen.settings.passphraseSet ? (
                <Button variant="secondary" onPress={() => setPage("download")}>
                  {t("backups.backup.download")}
                </Button>
              ) : (
                <Text>{t("backups.backup.noPassphrase")}</Text>
              )
            ) : (
              <Text>{t("backups.backup.localOnly")}</Text>
            )}
          </Stack>
        ) : (
          <Stack gap="md">
            <Text>{t("backups.backup.download.line")}</Text>
            <Form
              focusFirst
              error={download.error}
              onSubmit={(data) =>
                download.mutate({
                  name: backup.name,
                  password: String(data.get("password")),
                })
              }
            >
              <TextField
                name="password"
                type="password"
                label={t("backups.download.password")}
                autoComplete="current-password"
                required
                error={errors.field("password")}
              />
              <FormAlert message={errors.alert} />
              <Submit pending={download.isPending}>
                {t("backups.backup.download.submit", { size: backup.size })}
              </Submit>
            </Form>
          </Stack>
        )}
      </SheetPage>
    </Sheet>
  );
}
