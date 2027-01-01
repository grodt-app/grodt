// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeAll, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { TextField } from "../TextField/TextField";
import { ConfirmSheet } from "./ConfirmSheet";

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute("open");
  };
});

afterEach(cleanup);

function confirm(props: { onConfirm?: (data: FormData) => void } = {}) {
  return renderWithProvider(
    <ConfirmSheet
      title="Delete account"
      line="The account and its history go."
      open
      onClose={() => {}}
      onConfirm={props.onConfirm ?? (() => {})}
      pending={false}
      confirmLabel="Delete"
      passwordLabel="Password"
    />,
  );
}

test("it shows the password field and the confirm button", () => {
  confirm();
  expect(screen.getByLabelText("Password")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
});

test("the confirm button hands the form's data to onConfirm", () => {
  const onConfirm = vi.fn();
  confirm({ onConfirm });
  fireEvent.change(screen.getByLabelText("Password"), {
    target: { value: "hunter2" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(onConfirm).toHaveBeenCalledTimes(1);
  const data = onConfirm.mock.calls[0][0] as FormData;
  expect(data.get("password")).toBe("hunter2");
});

test("the error under the field and the alert are shown", () => {
  renderWithProvider(
    <ConfirmSheet
      title="Delete account"
      line="The account and its history go."
      open
      onClose={() => {}}
      onConfirm={() => {}}
      pending={false}
      confirmLabel="Delete"
      passwordLabel="Password"
      error="Wrong password."
      alert="It cannot be deleted."
    />,
  );
  expect(screen.getByText("Wrong password.")).toBeTruthy();
  expect(screen.getByRole("alert").textContent).toBe("It cannot be deleted.");
});

/** A sheet whose refusal arrives after it is shown, as the server's answer does. */
function Refused() {
  const [error, setError] = useState<string>();
  return (
    <>
      <button type="button" onClick={() => setError("Wrong password.")}>
        Refuse
      </button>
      <ConfirmSheet
        title="Delete account"
        line="The account and its history go."
        open
        onClose={() => {}}
        onConfirm={() => {}}
        pending={false}
        confirmLabel="Delete"
        passwordLabel="Password"
        error={error}
      />
    </>
  );
}

test("the confirm button is the form's Submit, enabled before the password is typed", () => {
  confirm();
  const button = screen.getByRole("button", {
    name: "Delete",
  }) as HTMLButtonElement;
  expect(button.disabled).toBe(false);
  expect(button.form).not.toBeNull();
});

test("a refusal moves the focus to the field", () => {
  renderWithProvider(<Refused />);
  // The refusal follows the button's press, so the focus is on it.
  screen.getByRole("button", { name: "Delete" }).focus();
  fireEvent.click(screen.getByRole("button", { name: "Refuse" }));
  expect(document.activeElement).toBe(screen.getByLabelText("Password"));
});

/** A sheet whose refusal of a field in its children arrives after it is shown. */
function RefusedField() {
  const [failure, setFailure] = useState<Error | null>(null);
  return (
    <>
      <button
        type="button"
        onClick={() => setFailure(new Error("Move it elsewhere."))}
      >
        Refuse
      </button>
      <ConfirmSheet
        title="Delete portfolio"
        line="The portfolio and its history go."
        open
        onClose={() => {}}
        onConfirm={() => {}}
        pending={false}
        confirmLabel="Delete"
        failure={failure}
      >
        <TextField
          name="moveTo"
          label="Move to"
          error={failure ? "Choose another portfolio." : undefined}
        />
      </ConfirmSheet>
    </>
  );
}

test("a refusal of a field in the children moves the focus to it", () => {
  renderWithProvider(<RefusedField />);
  // The refusal follows the button's press, so the focus is on it.
  screen.getByRole("button", { name: "Delete" }).focus();
  fireEvent.click(screen.getByRole("button", { name: "Refuse" }));
  expect(document.activeElement).toBe(screen.getByLabelText("Move to"));
});
