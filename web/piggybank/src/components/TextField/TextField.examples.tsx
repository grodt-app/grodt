import type { Example } from "#internal/examples";
import { TextField } from "./TextField";

export const examples: Example[] = [
  {
    name: "Default",
    render: () => <TextField name="name" label="Name" defaultValue="House" />,
  },
  {
    name: "With a hint",
    render: () => (
      <TextField
        name="name"
        label="Name"
        hint="As on your statement."
        defaultValue="House"
      />
    ),
  },
  {
    name: "With an error",
    render: () => (
      <TextField
        name="name"
        label="Name"
        defaultValue="House"
        error="That name is taken."
      />
    ),
  },
  {
    name: "Username",
    render: () => (
      <TextField
        name="username"
        label="Username"
        autoComplete="username"
        autoCapitalize="none"
        spellCheck={false}
        defaultValue="tester"
      />
    ),
  },
  {
    name: "Password",
    render: () => (
      <TextField
        name="password"
        label="Password"
        type="password"
        autoComplete="current-password"
        required
      />
    ),
  },
  {
    name: "Date",
    render: () => (
      <TextField
        name="date"
        label="Date"
        type="date"
        lang="en-GB"
        hint="20 November 2026"
        defaultValue="2026-11-20"
      />
    ),
  },
  {
    name: "Disabled",
    render: () => (
      <TextField name="name" label="Name" defaultValue="House" disabled />
    ),
  },
];
