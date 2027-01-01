import { useState } from "react";
import type { AvatarIcon } from "#internal/avatar-icons";
import type { Example } from "#internal/examples";
import { IconPicker, type IconPickerGroup } from "./IconPicker";

const groups: IconPickerGroup[] = [
  {
    label: "Money",
    choices: [
      { icon: "MdWallet", label: "Wallet" },
      { icon: "MdAccountBalance", label: "Bank" },
      { icon: "MdSavings", label: "Savings" },
      { icon: "MdCreditCard", label: "Credit card" },
    ],
  },
  {
    label: "Charts",
    choices: [
      { icon: "MdShowChart", label: "Line chart" },
      { icon: "MdPieChart", label: "Pie chart" },
    ],
  },
];

const none = {
  label: "Default",
  hint: "No icon of its own: it shows the wallet.",
};

function Picker({ initial }: { initial: AvatarIcon | null }) {
  const [value, setValue] = useState<AvatarIcon | null>(initial);
  return (
    <IconPicker
      name="icon"
      groups={groups}
      value={value}
      onChange={setValue}
      none={none}
    />
  );
}

export const examples: Example[] = [
  {
    name: "None chosen",
    render: () => <Picker initial={null} />,
  },
  {
    name: "An icon chosen",
    render: () => <Picker initial="MdSavings" />,
  },
];
