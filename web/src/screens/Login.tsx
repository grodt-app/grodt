import { AuthPage, Form, FormAlert, Submit, TextField } from "@grodt/piggybank";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "../api";
import type { LoginRequest, Me } from "../api.gen";
import { formErrors } from "../formErrors";
import { t } from "../messages";
import { startSession } from "../session";

export function Login() {
  const queryClient = useQueryClient();
  const logIn = useMutation({
    mutationFn: (body: LoginRequest) =>
      api<Me>("POST", "/api/v1/session", body),
    onSuccess: (me) => startSession(queryClient, me),
  });
  const err = logIn.error;
  const errors = formErrors(
    err,
    { username: "field.required", password: "field.required" },
    {
      explain: (e) =>
        e instanceof ApiError && e.code === "unauthenticated"
          ? t("login.wrong")
          : undefined,
    },
  );
  return (
    <AuthPage
      appName={t("app.name")}
      logoSrc="/icon.svg"
      title={t("login.title")}
    >
      <Form
        error={err}
        focusFirst
        onSubmit={(data) =>
          logIn.mutate({
            username: String(data.get("username")),
            password: String(data.get("password")),
          })
        }
      >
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
          autoComplete="current-password"
          required
          error={errors.field("password")}
        />
        <FormAlert message={errors.alert} />
        <Submit pending={logIn.isPending} always>
          {t("login.submit")}
        </Submit>
      </Form>
    </AuthPage>
  );
}
