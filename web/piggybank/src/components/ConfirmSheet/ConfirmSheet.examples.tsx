import { useState } from "react";
import type { Example } from "#internal/examples";
import { Button } from "../Button/Button";
import { TextField } from "../TextField/TextField";
import { ConfirmSheet } from "./ConfirmSheet";

function OpenConfirm({ withPassword = true }: { withPassword?: boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button onPress={() => setOpen(true)}>Delete account</Button>
      <ConfirmSheet
        title="Delete account"
        line="The account and its history go."
        open={open}
        onClose={() => setOpen(false)}
        onConfirm={() => setOpen(false)}
        pending={false}
        confirmLabel="Delete"
        passwordLabel={withPassword ? "Password" : undefined}
      />
    </>
  );
}

function ConfirmWithFields() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button onPress={() => setOpen(true)}>Delete brokerage</Button>
      <ConfirmSheet
        title="Delete brokerage"
        line="Its accounts and holdings go too."
        open={open}
        onClose={() => setOpen(false)}
        onConfirm={() => setOpen(false)}
        pending={false}
        confirmLabel="Delete"
        passwordLabel="Password"
        alert="Two accounts still hold transactions."
      >
        <TextField name="reason" label="Why?" />
      </ConfirmSheet>
    </>
  );
}

export const examples: Example[] = [
  {
    name: "With a password",
    render: () => <OpenConfirm />,
  },
  {
    name: "Without a password",
    render: () => <OpenConfirm withPassword={false} />,
  },
  {
    name: "With extra fields and an alert",
    render: () => <ConfirmWithFields />,
  },
];
