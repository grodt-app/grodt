import type { Example } from "#internal/examples";
import { Avatar } from "../Avatar/Avatar";
import { Tile } from "../Tile/Tile";
import { ChoiceList } from "./ChoiceList";

export const examples: Example[] = [
  {
    name: "Choices",
    render: () => (
      <ChoiceList
        choices={[
          {
            id: "portfolio",
            title: "Portfolio",
            detail: "A group of holdings",
            avatar: <Avatar icon="MdWallet" />,
            onPress: () => {},
          },
          {
            id: "account",
            title: "Account",
            detail: "A bank or a broker",
            label: "Account",
            avatar: <Tile icon="deposit" />,
            onPress: () => {},
          },
        ]}
      />
    ),
  },
];
