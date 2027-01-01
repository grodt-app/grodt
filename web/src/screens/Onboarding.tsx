import {
  AuthPage,
  Button,
  Form,
  FormAlert,
  SelectField,
  Stack,
  Submit,
  Text,
  TextField,
} from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, api } from "../api";
import {
  type List as ApiList,
  locales,
  type MarketDataProvider,
  type Me,
  type MeUpdate,
  type SetupRequest,
} from "../api.gen";
import { timeZones } from "../calendar";
import { currencyOptions } from "../currency";
import { formErrors } from "../formErrors";
import { closestLocale } from "../locale";
import { t } from "../messages";
import { checkConfirmed } from "../passwords";
import { refetchPlugins } from "../queries";
import { navigate } from "../router";
import { browserIo, installAndEnable } from "./pluginInstalls";

/**
 * The password the first step's user typed, for the Prices step's install: kept in memory only, never in storage.
 */
let setupPassword: string | null = null;

/**
 * Whether the Prices step is open: it is not a screen of its own, and App must keep showing it through a refetch
 * of the user.
 */
let pricesStep = false;

/** Whether the Prices step is open, for App not to leave it for the app. */
export const pricesOpen = () => pricesStep;

/** The setup code in the address's fragment, or the raw fragment when it is not properly encoded. */
function setupCodeFromAddress(): string {
  const hash = window.location.hash.slice(1);
  try {
    return decodeURIComponent(hash);
  } catch {
    return hash;
  }
}

/** Onboarding step 1, on a fresh install: the first user, made with the setup code from the server's console. */
export function Onboarding() {
  const queryClient = useQueryClient();
  const setUp = useMutation({
    mutationFn: (f: FormData) => {
      checkConfirmed(f, "password", "confirmPassword");
      const body: SetupRequest = {
        setupCode: String(f.get("setupCode")),
        username: String(f.get("username")),
        password: String(f.get("password")),
      };
      setupPassword = body.password;
      return api<Me>("POST", "/api/v1/setup", body);
    },
    onSuccess: (me) => {
      window.history.replaceState(null, "", "/");
      queryClient.setQueryData(["me"], me);
    },
    // Someone else finished setup first: the setup query then shows login.
    onError: (e) =>
      e instanceof ApiError &&
      e.code === "conflict" &&
      queryClient.invalidateQueries({ queryKey: ["setup"] }),
  });
  const err = setUp.error;
  const errors = formErrors(err, {
    setupCode: "onboarding.code.wrong",
    username: "field.username.invalid",
    password: "field.password.invalid",
    confirmPassword: "field.confirmPassword.mismatch",
  });
  return (
    <AuthPage
      appName={t("app.name")}
      logoSrc="/icon.svg"
      title={t("onboarding.title")}
    >
      <Stack gap="base">
        <Text tone="muted">{t("onboarding.intro")}</Text>
        <Form error={setUp.error} focusFirst onSubmit={(f) => setUp.mutate(f)}>
          <TextField
            name="setupCode"
            label={t("onboarding.code")}
            hint={t("onboarding.code.hint")}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            required
            defaultValue={setupCodeFromAddress()}
            error={errors.field("setupCode")}
          />
          <TextField
            name="username"
            label={t("field.username")}
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            required
            error={errors.field("username")}
          />
          <TextField
            name="password"
            type="password"
            label={t("field.password")}
            autoComplete="new-password"
            required
            error={errors.field("password")}
          />
          <TextField
            name="confirmPassword"
            type="password"
            label={t("field.confirmPassword")}
            autoComplete="new-password"
            required
            error={errors.field("confirmPassword")}
          />
          <FormAlert message={errors.alert} />
          <Submit pending={setUp.isPending}>{t("onboarding.submit")}</Submit>
        </Form>
      </Stack>
    </AuthPage>
  );
}

/** The home currency, time zone and number and date format selects, as in onboarding step 2 and Settings, drawing each field's error from errors. */
export function PreferenceFields({
  homeCurrency,
  timeZone,
  locale,
  errors,
}: {
  homeCurrency: string | null;
  timeZone: string;
  locale: string;
  errors: ReturnType<typeof formErrors>;
}) {
  const zones = timeZones(timeZone);
  return (
    <>
      <SelectField
        name="homeCurrency"
        label={t("field.homeCurrency")}
        defaultValue={homeCurrency ?? ""}
        required
        options={[["", t("field.homeCurrency.choose")], ...currencyOptions]}
        error={errors.field("homeCurrency")}
      />
      <SelectField
        name="timeZone"
        label={t("field.timeZone")}
        defaultValue={timeZone}
        required
        options={zones.map((z) => [z, z.replaceAll("_", " ")])}
        error={errors.field("timeZone")}
      />
      <SelectField
        name="locale"
        label={t("field.locale")}
        defaultValue={locale}
        required
        options={Object.entries(locales)}
        error={errors.field("locale")}
      />
    </>
  );
}

/** Onboarding step 2, for a user without a home currency or time zone: both, then the Prices step, or Home. */
export function OnboardingPreferences() {
  const queryClient = useQueryClient();
  const [me, setMe] = useState<Me | null>(null);
  const save = useMutation({
    mutationFn: (body: MeUpdate) => api<Me>("PATCH", "/api/v1/me", body),
    onSuccess: async (saved) => {
      const providers = await api<ApiList<MarketDataProvider>>(
        "GET",
        "/api/v1/market-data-providers",
      );
      if (providers.items.length === 0) {
        pricesStep = true;
        setMe(saved);
        return;
      }
      navigate("/");
      queryClient.setQueryData(["me"], saved);
    },
  });
  const err = save.error;
  const errors = formErrors(err, {
    homeCurrency: "field.homeCurrency.invalid",
    timeZone: "field.timeZone.invalid",
    locale: "field.locale.invalid",
  });
  if (me)
    return (
      <OnboardingPrices
        onDone={() => {
          setupPassword = null;
          pricesStep = false;
          navigate("/");
          queryClient.setQueryData(["me"], me);
        }}
      />
    );
  return (
    <AuthPage
      appName={t("app.name")}
      logoSrc="/icon.svg"
      title={t("preferences.title")}
    >
      <Stack gap="base">
        <Text tone="muted">{t("preferences.intro")}</Text>
        <Form
          error={save.error}
          focusFirst
          onSubmit={(f) =>
            save.mutate({
              username: null,
              homeCurrency: String(f.get("homeCurrency")),
              timeZone: String(f.get("timeZone")),
              locale: String(f.get("locale")),
            })
          }
        >
          <PreferenceFields
            homeCurrency={null}
            timeZone={Intl.DateTimeFormat().resolvedOptions().timeZone}
            locale={closestLocale(navigator.languages)}
            errors={errors}
          />
          <FormAlert message={errors.alert} />
          <Submit pending={save.isPending}>{t("preferences.submit")}</Submit>
        </Form>
      </Stack>
    </AuthPage>
  );
}

/** Onboarding step 3, the Prices step: install and enable Yahoo Finance from GitHub, or skip it. */
export function OnboardingPrices({ onDone }: { onDone: () => void }) {
  const queryClient = useQueryClient();
  const install = useMutation({
    mutationFn: async (f: FormData) => {
      const password = setupPassword ?? String(f.get("password") ?? "");
      await installAndEnable(browserIo, "grodt-app/plugin-yahoo", "", password);
    },
    onSuccess: async () => {
      await refetchPlugins(queryClient);
      onDone();
    },
  });
  const err = install.error;
  const errors = formErrors(
    err,
    setupPassword === null ? { password: "server" } : {},
    { explain: (e) => e.message },
  );
  return (
    <AuthPage
      appName={t("app.name")}
      logoSrc="/icon.svg"
      title={t("onboarding.prices.title")}
    >
      <Stack gap="md">
        <Text tone="muted">{t("onboarding.prices.intro")}</Text>
        <Text>{t("onboarding.prices.source")}</Text>
        <Text>{t("plugins.notice")}</Text>
        <Text>{t("plugins.notice.installation")}</Text>
        <Form
          error={install.error}
          focusFirst
          onSubmit={(f) => install.mutate(f)}
        >
          {setupPassword === null && (
            <TextField
              name="password"
              type="password"
              label={t("onboarding.prices.password")}
              autoComplete="current-password"
              required
              error={errors.field("password")}
            />
          )}
          <FormAlert message={errors.alert} />
          <Submit pending={install.isPending}>
            {t(
              install.isPending
                ? "onboarding.prices.busy"
                : "onboarding.prices.install",
            )}
          </Submit>
          <Button variant="text" onPress={onDone}>
            {t("onboarding.prices.skip")}
          </Button>
        </Form>
        <Text variant="label" tone="muted">
          {t("onboarding.prices.others")}
        </Text>
      </Stack>
    </AuthPage>
  );
}
