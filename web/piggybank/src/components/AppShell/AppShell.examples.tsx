import type { Example } from "#internal/examples";
import { Text } from "../Text/Text";
import { AppShell, type AppShellTab } from "./AppShell";

const tabs: AppShellTab[] = [
  { to: "/", label: "Home", icon: "home", current: true },
  { to: "/portfolios", label: "Portfolios", icon: "deposit", current: false },
  { to: "/settings", label: "Settings", icon: "settings", current: false },
];

const content = (
  <Text>The main column holds one screen: a title, then its sections.</Text>
);

export const examples: Example[] = [
  {
    name: "Expanded",
    render: () => (
      <AppShell
        navLabel="Navigation"
        tabs={tabs}
        collapsed={false}
        onToggleCollapsed={() => {}}
        collapseLabel="Collapse navigation"
        expandLabel="Expand navigation"
      >
        {content}
      </AppShell>
    ),
  },
  {
    name: "Collapsed",
    render: () => (
      <AppShell
        navLabel="Navigation"
        tabs={tabs}
        collapsed
        onToggleCollapsed={() => {}}
        collapseLabel="Collapse navigation"
        expandLabel="Expand navigation"
      >
        {content}
      </AppShell>
    ),
  },
];
