import type { Example } from "#internal/examples";
import { MoneyField } from "./MoneyField";

const formatMessage = (example: string) =>
  `Enter an amount, such as ${example}.`;

export const examples: Example[] = [
  {
    name: "Amount",
    render: () => (
      <MoneyField
        name="amount"
        label="Amount"
        locale="en-GB"
        formatMessage={formatMessage}
        defaultValue="12.50"
      />
    ),
  },
  {
    name: "With a hint",
    render: () => (
      <MoneyField
        name="amount"
        label="Amount"
        locale="en-GB"
        formatMessage={formatMessage}
        defaultValue="12.50"
        hint="In EUR, the instrument's currency."
      />
    ),
  },
  {
    name: "With an error",
    render: () => (
      <MoneyField
        name="amount"
        label="Amount"
        locale="en-GB"
        formatMessage={formatMessage}
        defaultValue="12.50"
        error="Enter an amount greater than zero."
      />
    ),
  },
];
