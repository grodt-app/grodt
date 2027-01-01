// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { Text } from "../Text/Text";
import { Section } from "./Section";

afterEach(cleanup);

test("its heading names the region", () => {
  renderWithProvider(
    <Section title="Holdings">
      <Text>Rows</Text>
    </Section>,
  );
  expect(screen.getByRole("region", { name: "Holdings" })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Holdings" }).tagName).toBe("H2");
});

test("a label names the region when it is not the title", () => {
  renderWithProvider(<Section title="Probe" label="Probe (plugin)" />);
  expect(screen.getByRole("region", { name: "Probe (plugin)" })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Probe" })).toBeTruthy();
});

test("without a title it has no heading and its label names the region", () => {
  renderWithProvider(
    <Section label="Holdings">
      <Text>Rows</Text>
    </Section>,
  );
  expect(screen.getByRole("region", { name: "Holdings" })).toBeTruthy();
  expect(screen.queryByRole("heading")).toBeNull();
  expect(screen.getByText("Rows")).toBeTruthy();
});

test("a badge follows its heading", () => {
  renderWithProvider(
    <Section
      title="Probe"
      badge={
        <Text inline variant="badge">
          Plugin
        </Text>
      }
    />,
  );
  expect(screen.getByText("Plugin")).toBeTruthy();
});

test("busy marks a ready section busy", () => {
  renderWithProvider(<Section title="Holdings" busy />);
  expect(
    screen.getByRole("region", { name: "Holdings" }).getAttribute("aria-busy"),
  ).toBe("true");
});

test("loading shows the provider's loading status and marks the section busy", () => {
  renderWithProvider(<Section title="Holdings" state="loading" />);
  expect(
    screen.getByRole("region", { name: "Holdings" }).getAttribute("aria-busy"),
  ).toBe("true");
  expect(screen.getByRole("status", { name: "Loading" })).toBeTruthy();
});

test("error without a line shows the provider's error label", () => {
  renderWithProvider(<Section title="Holdings" state="error" />);
  expect(screen.getByText("This could not be loaded just now.")).toBeTruthy();
});

test("error shows its line and a Retry that retries", () => {
  const onRetry = vi.fn();
  renderWithProvider(
    <Section
      title="Holdings"
      state="error"
      errorLine="Could not load holdings."
      onRetry={onRetry}
    />,
  );
  expect(screen.getByText("Could not load holdings.")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));
  expect(onRetry).toHaveBeenCalledTimes(1);
});

test("empty shows its line and an add button that adds", () => {
  const onAdd = vi.fn();
  renderWithProvider(
    <Section
      title="Holdings"
      state="empty"
      emptyLine="No holdings yet."
      onAdd={onAdd}
      addLabel="Add brokerage"
    />,
  );
  expect(screen.getByText("No holdings yet.")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Add brokerage" }));
  expect(onAdd).toHaveBeenCalledTimes(1);
});

test("empty uses emptyAddLabel for its add button when it has one", () => {
  const onAdd = vi.fn();
  renderWithProvider(
    <Section
      title="Holdings"
      state="empty"
      emptyLine="No holdings yet."
      onAdd={onAdd}
      addLabel="Add transaction"
      emptyAddLabel="Add"
    />,
  );
  expect(screen.queryByRole("button", { name: "Add transaction" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Add" }));
  expect(onAdd).toHaveBeenCalledTimes(1);
});

test("actions and the add button show only when ready", () => {
  renderWithProvider(
    <Section
      title="Holdings"
      state="loading"
      actions={<Text>2 portfolios</Text>}
      onAdd={() => {}}
      addLabel="Add brokerage"
    />,
  );
  expect(screen.queryByText("2 portfolios")).toBeNull();
  expect(screen.queryByRole("button", { name: "Add brokerage" })).toBeNull();
});

test("when ready actions and the add button sit in its heading", () => {
  const onAdd = vi.fn();
  renderWithProvider(
    <Section
      title="Holdings"
      actions={<Text>2 portfolios</Text>}
      onAdd={onAdd}
      addLabel="Add brokerage"
    />,
  );
  expect(screen.getByText("2 portfolios")).toBeTruthy();
  const add = screen.getByRole("button", { name: "Add brokerage" });
  expect(add.getAttribute("title")).toBe("Add brokerage");
  fireEvent.click(add);
  expect(onAdd).toHaveBeenCalledTimes(1);
});

test("framed false renders its children without a card", () => {
  renderWithProvider(
    <Section title="Holdings" framed={false}>
      <Text>Rows</Text>
    </Section>,
  );
  expect(screen.getByRole("region", { name: "Holdings" }).dataset.framed).toBe(
    "false",
  );
  expect(screen.getByText("Rows").dataset.padded).toBeUndefined();
});
