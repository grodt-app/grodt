import { useState } from "react";
import type { Example } from "#internal/examples";
import { Text } from "../Text/Text";
import { AmountField } from "./AmountField";

const currency = <Text variant="body-strong">EUR</Text>;
const formatMessage = (example: string) =>
  `Enter an amount, such as ${example}.`;

function ControlledAmount() {
  const [value, setValue] = useState("12.50");
  return (
    <AmountField
      name="amount"
      label="Amount"
      value={value}
      onChange={setValue}
      locale="en-GB"
      formatMessage={formatMessage}
      currency={currency}
    />
  );
}

export const examples: Example[] = [
  {
    name: "Amount",
    render: () => (
      <AmountField
        name="amount"
        label="Amount"
        defaultValue="12.50"
        locale="en-GB"
        formatMessage={formatMessage}
        currency={currency}
      />
    ),
  },
  {
    name: "Controlled",
    render: () => <ControlledAmount />,
  },
  {
    name: "Empty",
    render: () => (
      <AmountField
        name="amount"
        label="Amount"
        locale="en-GB"
        formatMessage={formatMessage}
        currency={currency}
      />
    ),
  },
  {
    name: "With an error",
    render: () => (
      <AmountField
        name="amount"
        label="Amount"
        defaultValue="0"
        locale="en-GB"
        formatMessage={formatMessage}
        error="Enter an amount greater than zero."
        currency={currency}
      />
    ),
  },
];
