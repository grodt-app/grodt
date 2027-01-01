import type { Example } from "#internal/examples";
import { SumList } from "../SumList/SumList";
import { Text } from "../Text/Text";
import { InfoPopover } from "./InfoPopover";

export const examples: Example[] = [
  {
    name: "Icon",
    render: () => (
      <InfoPopover
        label="How the change adds up"
        title="How the change adds up"
      >
        <SumList
          rows={[
            { id: "today", label: "Value today", value: "11 145,39 EUR" },
            {
              id: "start",
              label: "Value on 3 Jun 2026",
              value: "−7966,38 EUR",
            },
            { id: "paid", label: "Paid in", value: "−2800,00 EUR" },
          ]}
          result={{ label: "Change", value: "+379,01 EUR" }}
        />
      </InfoPopover>
    ),
  },
  {
    name: "Chip",
    render: () => (
      <InfoPopover
        label="Not in net worth"
        title="Not in net worth"
        chip="Not in net worth"
        icon="eye-off"
      >
        <Text>Home leaves Vince out of your net worth. Change it in Edit.</Text>
      </InfoPopover>
    ),
  },
];
