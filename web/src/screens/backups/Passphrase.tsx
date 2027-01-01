import {
  Button,
  CodeBox,
  Form,
  FormAlert,
  Sheet,
  SheetPage,
  Stack,
  Submit,
  Text,
  TextField,
} from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api } from "../../api";
import type {
  BackupPassphraseConfirmed,
  BackupPassphraseGenerated,
  BackupPassphraseRevealed,
} from "../../api.gen";
import { saveBlob } from "../../download";
import { formErrors } from "../../formErrors";
import { type MessageKey, t } from "../../messages";
import { meQuery } from "../../queries";
import { backupsKey } from "./shared";

const kitFile = "grodt-backup-emergency-kit.txt";

/** The emergency kit's text: the passphrase and how to restore with it. */
const kitText = (passphrase: string, generatedAt: string) =>
  t("backups.kit.file", { passphrase, generatedAt });

const saveKit = (passphrase: string, generatedAt: string) =>
  saveBlob(
    new Blob([kitText(passphrase, generatedAt)], {
      type: "text/plain;charset=utf-8",
    }),
    kitFile,
  );

/**
 * Generate a passphrase: the user's password, then the emergency kit the server answers once, to copy or download
 * before confirming it. A newer passphrase applies to new backups only.
 */
export function GenerateSheet({
  has,
  open,
  onClose,
  onConfirmed,
}: {
  has: boolean;
  open: boolean;
  onClose: () => void;
  onConfirmed: (message: MessageKey) => void;
}) {
  const queryClient = useQueryClient();
  const [generated, setGenerated] = useState<BackupPassphraseGenerated | null>(
    null,
  );
  const [saved, setSaved] = useState(false);
  // A sheet's close unmounts nothing: an answer that arrives after it must not reopen the kit.
  const showing = useRef(open);
  useEffect(() => {
    showing.current = open;
  }, [open]);
  const close = () => {
    setGenerated(null);
    setSaved(false);
    generate.reset();
    confirm.reset();
    onClose();
  };
  const generate = useMutation({
    mutationFn: (password: string) =>
      api<BackupPassphraseGenerated>("POST", "/api/v1/backup/passphrase", {
        password,
      }),
    onSuccess: (g) => {
      if (!showing.current) return;
      setGenerated(g);
      setSaved(false);
    },
  });
  const confirm = useMutation({
    mutationFn: (id: string) =>
      api<BackupPassphraseConfirmed>(
        "POST",
        "/api/v1/backup/passphrase/confirm",
        { id },
      ),
    onSuccess: (c) => {
      queryClient.setQueryData(backupsKey, c.screen);
      queryClient.invalidateQueries({ queryKey: meQuery.queryKey });
      onConfirmed(
        c.earlierRunBusy
          ? "backups.passphrase.earlierRunBusy"
          : "backups.passphrase.confirmed",
      );
      close();
    },
  });
  const generateErrors = formErrors(generate.error, {
    password: "backups.passphrase.password.wrong",
  });
  const confirmErrors = formErrors(confirm.error, { id: "server" });
  return (
    <Sheet
      title={
        generated
          ? t("backups.kit.title")
          : t(
              has
                ? "backups.passphrase.regenerate"
                : "backups.passphrase.generate",
            )
      }
      open={open}
      onClose={close}
    >
      {generated ? (
        <SheetPage>
          <Stack gap="md">
            <Text>{t("backups.kit.disclaimer")}</Text>
            <CodeBox
              label={t("backups.encryption.passphrase")}
              text={generated.passphrase}
              copyLabel={t("backups.kit.copy")}
              copiedLabel={t("backups.kit.copied")}
              copyFailedLabel={t("backups.kit.copyFailed")}
              onCopied={() => setSaved(true)}
            />
            <Button
              variant="secondary"
              onPress={() => {
                saveKit(generated.passphrase, generated.generatedAt);
                setSaved(true);
              }}
            >
              {t("backups.kit.download")}
            </Button>
            {!saved && <Text>{t("backups.kit.confirmFirst")}</Text>}
            <Form
              error={confirm.error}
              onSubmit={() => confirm.mutate(generated.id)}
            >
              <FormAlert
                message={confirmErrors.field("id") ?? confirmErrors.alert}
              />
              <Submit pending={confirm.isPending} blocked={!saved}>
                {t("backups.kit.confirm")}
              </Submit>
            </Form>
            <Button variant="secondary" onPress={close}>
              {t("backups.passphrase.cancel")}
            </Button>
          </Stack>
        </SheetPage>
      ) : (
        <Stack gap="md">
          <Text>
            {t(
              has
                ? "backups.passphrase.regenerateWarning"
                : "backups.passphrase.generateLine",
            )}
          </Text>
          <Form
            focusFirst
            error={generate.error}
            onSubmit={(data) => generate.mutate(String(data.get("password")))}
          >
            <TextField
              name="password"
              type="password"
              label={t("backups.passphrase.password")}
              autoComplete="current-password"
              required
              error={generateErrors.field("password")}
            />
            <FormAlert message={generateErrors.alert} />
            <Submit pending={generate.isPending}>
              {t(
                has
                  ? "backups.passphrase.continue"
                  : "backups.passphrase.generate",
              )}
            </Submit>
          </Form>
          <Button variant="secondary" onPress={close}>
            {t("backups.passphrase.cancel")}
          </Button>
        </Stack>
      )}
    </Sheet>
  );
}

/**
 * The revealed passphrase: shown in a sheet, or written to the emergency kit file with the date it was confirmed.
 * Both ask for the user's password, and the passphrase lives only in this sheet's state.
 */
export function RevealSheet({
  mode,
  open,
  onClose,
}: {
  mode: "show" | "download";
  open: boolean;
  onClose: () => void;
}) {
  const [revealed, setRevealed] = useState<BackupPassphraseRevealed | null>(
    null,
  );
  // A passphrase that arrives after the sheet closed must not be shown, nor written to a file.
  const showing = useRef(open);
  useEffect(() => {
    showing.current = open;
  }, [open]);
  const close = () => {
    setRevealed(null);
    reveal.reset();
    onClose();
  };
  const reveal = useMutation({
    mutationFn: (password: string) =>
      api<BackupPassphraseRevealed>(
        "POST",
        "/api/v1/backup/passphrase/reveal",
        { password },
      ),
    onSuccess: (r) => {
      if (!showing.current) return;
      if (mode === "download") {
        saveKit(r.passphrase, r.confirmedAt ?? "");
        close();
        return;
      }
      setRevealed(r);
    },
  });
  const errors = formErrors(reveal.error, {
    password: "backups.passphrase.password.wrong",
  });
  return (
    <Sheet
      title={
        revealed
          ? t("backups.passphrase.show.pageTitle")
          : t(
              mode === "show"
                ? "backups.passphrase.show.title"
                : "backups.passphrase.download.title",
            )
      }
      open={open}
      onClose={close}
    >
      {revealed ? (
        <SheetPage>
          <Stack gap="md">
            <Text>{t("backups.passphrase.show.keepLine")}</Text>
            <CodeBox
              label={t("backups.encryption.passphrase")}
              text={revealed.passphrase}
              copyLabel={t("backups.kit.copy")}
              copiedLabel={t("backups.kit.copied")}
              copyFailedLabel={t("backups.kit.copyFailed")}
            />
            <Button
              variant="secondary"
              onPress={() =>
                saveKit(revealed.passphrase, revealed.confirmedAt ?? "")
              }
            >
              {t("backups.kit.download")}
            </Button>
            <Button onPress={close}>{t("backups.passphrase.done")}</Button>
          </Stack>
        </SheetPage>
      ) : (
        <Stack gap="md">
          <Text>{t("backups.passphrase.revealLine")}</Text>
          <Form
            focusFirst
            error={reveal.error}
            onSubmit={(data) => reveal.mutate(String(data.get("password")))}
          >
            <TextField
              name="password"
              type="password"
              label={t("backups.passphrase.password")}
              autoComplete="current-password"
              required
              error={errors.field("password")}
            />
            <FormAlert message={errors.alert} />
            <Submit pending={reveal.isPending}>
              {t(
                mode === "show"
                  ? "backups.passphrase.show.submit"
                  : "backups.passphrase.download.submit",
              )}
            </Submit>
          </Form>
          <Button variant="secondary" onPress={close}>
            {t("backups.passphrase.cancel")}
          </Button>
        </Stack>
      )}
    </Sheet>
  );
}
