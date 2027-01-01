import type { Example } from "#internal/examples";
import { Button } from "../Button/Button";
import { List } from "../List/List";
import { Text } from "../Text/Text";
import { Section } from "./Section";

const rows = <Text>Cash and investments</Text>;

export const examples: Example[] = [
  {
    name: "Ready",
    render: () => <Section title="Accounts">{rows}</Section>,
  },
  {
    name: "Ready with actions",
    render: () => (
      <Section
        title="Accounts"
        actions={
          <Text variant="label" tone="muted">
            2 portfolios
          </Text>
        }
        addLabel="Add brokerage"
        onAdd={() => {}}
      >
        {rows}
      </Section>
    ),
  },
  {
    name: "With a badge",
    render: () => (
      <Section
        title="Probe"
        label="Probe (plugin)"
        badge={
          <Text inline variant="badge">
            Plugin
          </Text>
        }
      >
        {rows}
      </Section>
    ),
  },
  {
    name: "Busy",
    render: () => (
      <Section title="Accounts" busy>
        {rows}
      </Section>
    ),
  },
  {
    name: "Loading",
    render: () => <Section title="Accounts" state="loading" />,
  },
  {
    name: "Error",
    render: () => (
      <Section
        title="Accounts"
        state="error"
        errorLine="Could not load accounts."
        onRetry={() => {}}
      />
    ),
  },
  {
    name: "Empty",
    render: () => (
      <Section
        title="Accounts"
        state="empty"
        emptyLine="No accounts yet."
        addLabel="Add brokerage"
        emptyAddLabel="Add"
        onAdd={() => {}}
      />
    ),
  },
  {
    name: "Framed",
    render: () => (
      <Section title="Accounts" framed={false}>
        <Button variant="text">Cash and investments</Button>
      </Section>
    ),
  },
  {
    name: "Without a title",
    render: () => (
      <Section label="Holdings">
        <List
          items={[
            {
              id: "vwce",
              title: "VWCE · XETR",
              detail: "EUR · You hold 2",
              value: "€ 1,200.00",
            },
            { id: "cash", title: "Cash", value: "€ 400.00" },
          ]}
        />
      </Section>
    ),
  },
];
