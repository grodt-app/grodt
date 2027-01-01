import type { Example } from "#internal/examples";
import { Avatar } from "./Avatar";

export const examples: Example[] = [
  {
    name: "Initials",
    render: () => <Avatar name="Erste Bank" />,
  },
  {
    name: "Portfolio icon",
    render: () => <Avatar icon="MdWallet" />,
  },
  {
    name: "Default icon",
    render: () => <Avatar icon={null} />,
  },
  {
    name: "Portfolio icon, medium, soft",
    render: () => <Avatar icon="MdWallet" size="medium" tone="soft" />,
  },
  {
    name: "Mini",
    render: () => <Avatar name="Erste Bank" size="mini" />,
  },
  {
    name: "Empty",
    render: () => <Avatar empty />,
  },
  {
    name: "Large",
    render: () => <Avatar name="Erste Bank" size="large" />,
  },
];
