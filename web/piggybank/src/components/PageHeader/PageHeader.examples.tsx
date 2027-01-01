import type { Example } from "#internal/examples";
import { Avatar } from "../Avatar/Avatar";
import { Button } from "../Button/Button";
import { Icon } from "../Icon/Icon";
import { InfoPopover } from "../InfoPopover/InfoPopover";
import { Text } from "../Text/Text";
import { PageHeader } from "./PageHeader";

export const examples: Example[] = [
  {
    name: "Without back",
    render: () => <PageHeader title="Portfolios" />,
  },
  {
    name: "With trail",
    render: () => (
      <PageHeader
        title="Portfolio"
        trail={[
          { label: "Home", to: "/" },
          { label: "Portfolios", to: "/portfolios" },
        ]}
      />
    ),
  },
  {
    name: "With trail of actions",
    render: () => (
      <PageHeader
        title="Portfolio"
        trail={[
          { label: "Home", onPress: () => {} },
          { label: "Portfolios", onPress: () => {} },
        ]}
      />
    ),
  },
  {
    name: "With one parent",
    render: () => (
      <PageHeader
        title="Region and currency"
        trail={[{ label: "Settings", to: "/settings" }]}
      />
    ),
  },
  {
    name: "With a brokerage trail",
    render: () => (
      <PageHeader
        title="Main"
        trail={[
          { label: "Home", to: "/" },
          { label: "Erste", to: "/brokerages/erste" },
        ]}
      />
    ),
  },
  {
    name: "With trail and menu",
    render: () => (
      <PageHeader
        title="Main"
        trail={[
          { label: "Home", to: "/" },
          { label: "Erste", to: "/brokerages/erste" },
        ]}
        action={<Button variant="text">Edit</Button>}
        menu={[
          { label: "Archive portfolio", onSelect: () => {} },
          { label: "Delete portfolio", tone: "danger", onSelect: () => {} },
        ]}
      />
    ),
  },
  {
    name: "With avatar",
    render: () => (
      <PageHeader
        title="Brokerage"
        avatar={<Icon name="globe" />}
        trail={[
          { label: "Home", to: "/" },
          { label: "Portfolios", to: "/portfolios" },
        ]}
      />
    ),
  },
  {
    name: "With avatar and chip",
    render: () => (
      <PageHeader
        title="Home"
        avatar={<Icon name="home" />}
        trail={[
          { label: "Home", to: "/" },
          { label: "Portfolios", to: "/portfolios" },
        ]}
        chip={
          <InfoPopover
            label="Not in net worth"
            title="Not in net worth"
            chip="Not in net worth"
            icon="eye-off"
          >
            <Text>
              Home leaves Vince out of your net worth. Change it in Edit.
            </Text>
          </InfoPopover>
        }
      />
    ),
  },
  {
    name: "With trail, avatar, chip and line",
    render: () => (
      <PageHeader
        title="Portfolio"
        trail={[
          { label: "Home", to: "/" },
          { label: "Portfolios", to: "/portfolios" },
        ]}
        avatar={<Avatar icon="MdWallet" size="medium" tone="soft" />}
        chip={
          <InfoPopover
            label="Not in net worth"
            title="Not in net worth"
            chip="Not in net worth"
            icon="eye-off"
          >
            <Text>This portfolio is left out of your net worth.</Text>
          </InfoPopover>
        }
        line="EUR · Euro"
        menu={[
          { label: "Archive portfolio", onSelect: () => {} },
          { label: "Delete portfolio", tone: "danger", onSelect: () => {} },
        ]}
      />
    ),
  },
  {
    name: "With action",
    render: () => (
      <PageHeader
        title="Portfolio"
        trail={[
          { label: "Home", to: "/" },
          { label: "Portfolios", to: "/portfolios" },
        ]}
        action={<Button variant="text">Edit</Button>}
      />
    ),
  },
  {
    name: "With menu",
    render: () => (
      <PageHeader
        title="Portfolio"
        trail={[
          { label: "Home", to: "/" },
          { label: "Portfolios", to: "/portfolios" },
        ]}
        action={<Button variant="text">Edit</Button>}
        menu={[
          { label: "Archive portfolio", onSelect: () => {} },
          { label: "Delete portfolio", tone: "danger", onSelect: () => {} },
        ]}
      />
    ),
  },
];
