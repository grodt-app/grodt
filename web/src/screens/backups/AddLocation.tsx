import {
  ChoiceList,
  Form,
  FormAlert,
  Link,
  SelectField,
  Sheet,
  SheetPage,
  Stack,
  Submit,
  Text,
  TextField,
  Tile,
} from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api";
import type {
  BackupAddable,
  BackupLocationCreate,
  BackupsScreen,
} from "../../api.gen";
import { type FieldMessage, formErrors } from "../../formErrors";
import { t } from "../../messages";
import { backupsKey, keepOptions, useBackupsScreen } from "./shared";

/**
 * Add a location of a destination a plugin declares: choose its kind, then its name, keep count and connection. The
 * new location is off until its page turns it on.
 */
export function AddLocationSheet({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const screen = useBackupsScreen();
  const queryClient = useQueryClient();
  const [destination, setDestination] = useState<BackupAddable | null>(null);
  const close = () => {
    setDestination(null);
    add.reset();
    onClose();
  };
  const add = useMutation({
    mutationFn: (body: BackupLocationCreate) =>
      api<BackupsScreen>("POST", "/api/v1/backup/locations", body),
    onSuccess: (s) => {
      queryClient.setQueryData(backupsKey, s);
      close();
    },
  });
  const s = screen.data;
  if (!s) return null;
  if (!destination)
    return (
      <Sheet title={t("backups.add.title")} open={open} onClose={close}>
        <SheetPage>
          <Stack gap="md">
            <ChoiceList
              choices={s.addableDestinations.map((d) => ({
                id: d.id,
                title: d.name,
                avatar: <Tile icon="cloud" />,
                onPress: () => {
                  add.reset();
                  setDestination(d);
                },
              }))}
            />
            <Text>
              {t("backups.location.plugins.more")}{" "}
              <Link to="/settings/plugins">{t("plugins.title")}</Link>
            </Text>
          </Stack>
        </SheetPage>
      </Sheet>
    );
  const shown: Record<string, FieldMessage> = {
    name: "server",
    keep: "server",
  };
  for (const setting of destination.settings)
    shown[`settings.${setting.key}`] = "server";
  const errors = formErrors(add.error, shown);
  return (
    <Sheet
      title={destination.name}
      open={open}
      onClose={close}
      onBack={() => setDestination(null)}
    >
      <SheetPage>
        <Form
          focusFirst
          error={add.error}
          onSubmit={(data) => {
            const settings: Record<string, string> = {};
            for (const setting of destination.settings)
              settings[setting.key] = String(
                data.get(`setting-${setting.key}`) ?? "",
              );
            add.mutate({
              destination: destination.id,
              name: String(data.get("name")),
              keep: Number(data.get("keep")),
              settings: destination.settings.length === 0 ? null : settings,
            });
          }}
        >
          <TextField
            name="name"
            label={t("backups.location.name")}
            placeholder={destination.name}
            required
            error={errors.field("name")}
          />
          <SelectField
            name="keep"
            label={t("backups.location.keep")}
            options={keepOptions(7)}
            defaultValue="7"
            error={errors.field("keep")}
          />
          <Text>{t("backups.location.connection")}</Text>
          {destination.settings.map((setting) => (
            <TextField
              key={setting.key}
              name={`setting-${setting.key}`}
              label={setting.label}
              type={setting.secret ? "password" : "text"}
              autoComplete={setting.secret ? "new-password" : "off"}
              required={setting.required}
              error={errors.field(`settings.${setting.key}`)}
            />
          ))}
          <FormAlert message={errors.alert} />
          <Submit pending={add.isPending}>{t("backups.add.submit")}</Submit>
        </Form>
      </SheetPage>
    </Sheet>
  );
}
