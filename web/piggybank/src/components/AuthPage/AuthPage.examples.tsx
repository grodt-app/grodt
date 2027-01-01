import type { Example } from "#internal/examples";
import { Button } from "../Button/Button";
import { Text } from "../Text/Text";
import { AuthPage } from "./AuthPage";

export const examples: Example[] = [
  {
    name: "Log in",
    render: () => (
      <AuthPage appName="Grodt" logoSrc="/icon.svg" title="Log in">
        <Text tone="muted">Email and password</Text>
        <Button variant="primary">Log in</Button>
      </AuthPage>
    ),
  },
  {
    name: "Onboarding",
    render: () => (
      <AuthPage appName="Grodt" logoSrc="/icon.svg" title="Welcome">
        <Text tone="muted">Create the first account.</Text>
        <Button variant="primary">Continue</Button>
      </AuthPage>
    ),
  },
];
