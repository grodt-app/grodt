import {
  Avatar,
  Badge,
  Button,
  Form,
  FormAlert,
  List,
  Notice,
  PageHeader,
  Section,
  Submit,
  TextField,
  Tile,
} from "@grodt/piggybank";
import {
  type UseMutationResult,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import type { ReactNode } from "react";
import { api } from "../api";
import type {
  Me,
  Meta,
  MeUpdate,
  PasswordChange,
  ServerUpdate,
} from "../api.gen";
import { formErrors } from "../formErrors";
import { t } from "../messages";
import { checkConfirmed } from "../passwords";
import { meQuery } from "../queries";
import { navigate } from "../router";
import { underSettings } from "../trails";
import { PreferenceFields } from "./Onboarding";

// Each form sends only its own fields; null leaves the others as they are.
function patchMe(f: FormData) {
  const field = (name: string) => (f.has(name) ? String(f.get(name)) : null);
  const body: MeUpdate = {
    username: field("username"),
    homeCurrency: field("homeCurrency"),
    timeZone: field("timeZone"),
    locale: field("locale"),
  };
  return api<Me>("PATCH", "/api/v1/me", body);
}

/** Settings itself: the groups of settings, each a link to its screen. */
export function Settings() {
  const meta = useQuery({
    queryKey: ["meta"],
    queryFn: () => api<Meta>("GET", "/api/v1/meta"),
  });
  const update = useQuery({
    queryKey: ["server-update"],
    queryFn: () => api<ServerUpdate>("GET", "/api/v1/server/update"),
  });
  // App shows Settings only once it knows who is logged in, so this is answered from the cache.
  const me = useQuery(meQuery);
  const queryClient = useQueryClient();
  const logOut = useMutation({
    mutationFn: () => api("DELETE", "/api/v1/session"),
    // Even when it failed (the session may have ended already), ask again who is logged in, and forget every answer
    // given to this user.
    onSettled: () => {
      navigate("/");
      queryClient.resetQueries();
    },
  });
  if (!me.data) return null; // see above: never the case
  return (
    <>
      <PageHeader title={t("nav.settings")} />
      <Section title={t("settings.account")} state="ready">
        <List
          items={[
            {
              id: "account",
              to: "/settings/account",
              avatar: <Avatar name={me.data.username} />,
              title: me.data.username,
              detail: t("settings.profile"),
            },
            {
              id: "region",
              to: "/settings/region",
              avatar: <Tile icon="globe" />,
              title: t("settings.region"),
              detail: `${me.data.homeCurrency ?? ""} · ${(me.data.timeZone ?? "").replaceAll("_", " ")}`,
            },
          ]}
        />
      </Section>
      <Section title={t("settings.installation")} state="ready">
        <List
          items={[
            {
              id: "plugins",
              to: "/settings/plugins",
              avatar: <Tile icon="plugin" />,
              title: t("plugins.title"),
              detail: t("settings.plugins.detail"),
            },
            {
              id: "market-data",
              to: "/settings/market-data",
              avatar: <Tile icon="search" />,
              title: t("marketData.title"),
              detail: t("settings.marketData.detail"),
            },
            {
              id: "jobs",
              to: "/settings/jobs",
              avatar: <Tile icon="clock" />,
              title: t("jobs.title"),
              detail: t("settings.jobs.detail"),
            },
            {
              id: "backups",
              to: "/settings/backups",
              avatar: <Tile icon="archive" />,
              title: t("backups.title"),
              detail: t("settings.backups.detail"),
              badge: me.data.backupNotice ? (
                <Badge>{t("settings.backups.notEncrypted")}</Badge>
              ) : undefined,
            },
          ]}
        />
      </Section>
      <Section
        title={t("settings.about")}
        state={meta.isPending ? "loading" : meta.isError ? "error" : "ready"}
        errorLine={t("section.error")}
        onRetry={() => meta.refetch()}
      >
        <List
          items={[
            {
              id: "version",
              to: "/settings/version",
              avatar: <Tile icon="update" />,
              title: t("settings.version"),
              detail: meta.data?.serverVersion,
              badge: update.data?.latest ? (
                <Badge>{t("version.badge")}</Badge>
              ) : undefined,
            },
          ]}
        />
      </Section>
      <Button
        variant="secondary"
        wide
        onPress={() => logOut.mutate()}
        disabled={logOut.isPending}
      >
        {t("settings.logOut")}
      </Button>
    </>
  );
}

/** Settings' account screen: the username and the password. */
export function SettingsAccount() {
  // App shows Settings only once it knows who is logged in, so this is answered from the cache.
  const me = useQuery(meQuery);
  const queryClient = useQueryClient();
  const onSaved = (saved: Me) =>
    queryClient.setQueryData(meQuery.queryKey, saved);
  const username = useMutation({ mutationFn: patchMe, onSuccess: onSaved });
  const password = useMutation({
    mutationFn: (f: FormData) => {
      checkConfirmed(f, "newPassword", "confirmNewPassword");
      const body: PasswordChange = {
        currentPassword: String(f.get("currentPassword")),
        newPassword: String(f.get("newPassword")),
      };
      return api("POST", "/api/v1/me/password", body);
    },
  });
  const usernameErrors = formErrors(
    username.error,
    { username: "field.username.invalid" },
    { conflict: { field: "username", message: "field.username.taken" } },
  );
  const passwordErrors = formErrors(password.error, {
    currentPassword: "field.currentPassword.wrong",
    newPassword: "field.password.invalid",
    confirmNewPassword: "field.confirmPassword.mismatch",
  });
  if (!me.data) return null; // see above: never the case
  return (
    <>
      <PageHeader trail={underSettings()} title={t("settings.account")} />
      <Section title={t("settings.username")} state="ready" framed={false}>
        <SaveForm
          save={username}
          alert={usernameErrors.alert}
          submit={t("form.save")}
          saved={t("form.saved")}
        >
          <TextField
            name="username"
            label={t("field.username")}
            defaultValue={me.data.username}
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            required
            error={usernameErrors.field("username")}
          />
        </SaveForm>
      </Section>
      <Section title={t("settings.password")} state="ready" framed={false}>
        <SaveForm
          save={password}
          alert={passwordErrors.alert}
          submit={t("settings.password.submit")}
          saved={t("settings.password.saved")}
          reset
        >
          <TextField
            name="currentPassword"
            type="password"
            label={t("field.currentPassword")}
            autoComplete="current-password"
            required
            error={passwordErrors.field("currentPassword")}
          />
          <TextField
            name="newPassword"
            type="password"
            label={t("field.newPassword")}
            autoComplete="new-password"
            required
            error={passwordErrors.field("newPassword")}
          />
          <TextField
            name="confirmNewPassword"
            type="password"
            label={t("field.confirmNewPassword")}
            autoComplete="new-password"
            required
            error={passwordErrors.field("confirmNewPassword")}
          />
        </SaveForm>
      </Section>
    </>
  );
}

/** Settings' region screen: the home currency, time zone and number and date format. */
export function SettingsRegion() {
  // App shows Settings only once it knows who is logged in, so this is answered from the cache.
  const me = useQuery(meQuery);
  const queryClient = useQueryClient();
  const preferences = useMutation({
    mutationFn: patchMe,
    onSuccess: (saved: Me) => {
      queryClient.setQueryData(meQuery.queryKey, saved);
      // Every screen was written in the old home currency, time zone or locale.
      queryClient.removeQueries({ queryKey: ["screens"] });
    },
  });
  const errors = formErrors(preferences.error, {
    homeCurrency: "field.homeCurrency.invalid",
    timeZone: "field.timeZone.invalid",
    locale: "field.locale.invalid",
  });
  if (!me.data) return null; // see above: never the case
  return (
    <>
      <PageHeader trail={underSettings()} title={t("settings.region")} />
      <Section
        title={t("settings.region.formats")}
        state="ready"
        framed={false}
      >
        <SaveForm
          save={preferences}
          alert={errors.alert}
          submit={t("form.save")}
          saved={t("form.saved")}
        >
          <PreferenceFields
            homeCurrency={me.data.homeCurrency}
            timeZone={
              me.data.timeZone ??
              Intl.DateTimeFormat().resolvedOptions().timeZone
            }
            locale={me.data.locale}
            errors={errors}
          />
        </SaveForm>
      </Section>
    </>
  );
}

/**
 * A form of Settings that saves its fields with save, then says saved; reset empties it after saving. Its fields draw
 * their errors themselves, and alert is the error that none of them shows.
 */
function SaveForm({
  save,
  alert,
  submit,
  saved,
  reset,
  children,
}: {
  save: UseMutationResult<unknown, Error, FormData>;
  alert: string | undefined;
  submit: string;
  saved: string;
  reset?: boolean;
  children: ReactNode;
}) {
  return (
    <Form
      error={save.error}
      onSubmit={(data, form) =>
        save.mutate(data, { onSuccess: () => reset && form.reset() })
      }
    >
      {children}
      <FormAlert message={alert} />
      {save.isSuccess && <Notice>{saved}</Notice>}
      <Submit
        pending={save.isPending}
        needsChange={!reset}
        baseline={save.data}
      >
        {submit}
      </Submit>
    </Form>
  );
}
