import {
  AppShell,
  type AppShellTab,
  AuthPage,
  Button,
  type IconName,
  PiggyBankProvider,
  Stack,
  Text,
} from "@grodt/piggybank";
import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { ApiError, api } from "./api";
import type { SetupStatus } from "./api.gen";
import { t } from "./messages";
import { meQuery, pluginUIQuery } from "./queries";
import { match, navigate, usePath } from "./router";
import { AccountScreen } from "./screens/Account";
import { BackupsScreen } from "./screens/Backups";
import { BrokerageScreen } from "./screens/Brokerage";
import { AllBackupsScreen } from "./screens/backups/AllBackups";
import { AutomaticScreen } from "./screens/backups/Automatic";
import { LocationScreen } from "./screens/backups/Location";
import { HoldingScreen } from "./screens/Holding";
import { HoldingLotsScreen } from "./screens/HoldingLots";
import { HoldingsScreen } from "./screens/Holdings";
import { Home } from "./screens/Home";
import { JobsScreen } from "./screens/Jobs";
import { Login } from "./screens/Login";
import { MarketDataScreen } from "./screens/MarketData";
import { NotFound } from "./screens/NotFound";
import {
  Onboarding,
  OnboardingPreferences,
  pricesOpen,
} from "./screens/Onboarding";
import { Plan } from "./screens/Plan";
import { PluginScreen } from "./screens/PluginScreen";
import { PluginsScreen } from "./screens/Plugins";
import { PortfolioScreen } from "./screens/Portfolio";
import { AddPluginScreen } from "./screens/plugins/AddPlugin";
import { PluginPage } from "./screens/plugins/PluginPage";
import { PluginPreview } from "./screens/plugins/PluginPreview";
import { Settings, SettingsAccount, SettingsRegion } from "./screens/Settings";
import { TransactionScreen } from "./screens/Transaction";
import { TransactionsScreen } from "./screens/Transactions";
import { VersionScreen } from "./screens/Version";
import { Wealth } from "./screens/Wealth";

// Every screen, by path pattern; the first match is shown.
const screens: [string, (params: Record<string, string>) => ReactNode][] = [
  ["/", () => <Home />],
  ["/plan", () => <Plan />],
  ["/wealth", () => <Wealth />],
  ["/settings", () => <Settings />],
  ["/settings/account", () => <SettingsAccount />],
  ["/settings/region", () => <SettingsRegion />],
  ["/settings/plugins", () => <PluginsScreen />],
  ["/settings/plugins/add", () => <AddPluginScreen />],
  [
    "/settings/plugins/add/:owner/:name",
    ({ owner, name }) => (
      <PluginPreview key={`${owner}/${name}`} repo={`${owner}/${name}`} />
    ),
  ],
  ["/settings/plugins/:id", ({ id }) => <PluginPage key={id} id={id} />],
  ["/settings/market-data", () => <MarketDataScreen />],
  ["/settings/jobs", () => <JobsScreen />],
  ["/settings/backups", () => <BackupsScreen />],
  ["/settings/version", () => <VersionScreen />],
  ["/settings/backups/all", () => <AllBackupsScreen />],
  [
    "/settings/backups/all/:kind",
    ({ kind }) => <AllBackupsScreen key={kind} kind={kind} />,
  ],
  ["/settings/backups/automatic", () => <AutomaticScreen />],
  [
    "/settings/backups/locations/:id",
    ({ id }) => <LocationScreen key={id} id={id} />,
  ],
  ["/brokerages/:id", ({ id }) => <BrokerageScreen key={id} id={id} />],
  ["/accounts/:id", ({ id }) => <AccountScreen key={id} id={id} />],
  ["/portfolios/:id", ({ id }) => <PortfolioScreen key={id} id={id} />],
  ["/holdings", () => <HoldingsScreen />],
  ["/holdings/:id", ({ id }) => <HoldingScreen key={id} id={id} />],
  ["/holdings/:id/lots", ({ id }) => <HoldingLotsScreen key={id} id={id} />],
  ["/transactions", () => <TransactionsScreen />],
  ["/transactions/:id", ({ id }) => <TransactionScreen key={id} id={id} />],
  [
    "/plugins/:pluginId/:entry",
    ({ pluginId, entry }) => (
      <PluginScreen
        key={`${pluginId}/${entry}`}
        pluginId={pluginId}
        entry={entry}
      />
    ),
  ],
];

// The Plan screen is reached from Home, so Home stays marked in the navigation on it.
const underHome = /^\/plan(\/|$)/;
// Detail screens and the Transactions screen are reached from Wealth, so Wealth stays marked in the navigation on them.
const underWealth = /^\/(brokerages|accounts|portfolios|transactions)(\/|$)/;

type Tab = { to: string; label: string; icon: IconName };

// The core's navigation entries; the plugins' go between them.
const home: Tab = {
  to: "/",
  label: t("nav.home"),
  icon: "home",
};
const wealth: Tab = {
  to: "/wealth",
  label: t("nav.wealth"),
  icon: "pie",
};
const holdings: Tab = {
  to: "/holdings",
  label: t("nav.holdings"),
  icon: "layers",
};
const settings: Tab = {
  to: "/settings",
  label: t("nav.settings"),
  icon: "settings",
};

/** Gives every screen the app's navigation and the shared chrome labels. */
export function App() {
  return (
    <PiggyBankProvider
      navigate={navigate}
      labels={{
        back: t("detail.back"),
        backTo: (name) => t("detail.backTo", { name }),
        breadcrumb: t("detail.breadcrumb"),
        close: t("sheet.close"),
        more: t("detail.more"),
        loading: t("section.loading"),
        error: t("section.error"),
        retry: t("section.retry"),
        seeAll: t("rows.seeAll"),
      }}
    >
      <Root />
    </PiggyBankProvider>
  );
}

/**
 * Onboarding on a fresh install, login for a visitor who is not logged in, onboarding step 2 for a user without a
 * home currency or time zone, and the app otherwise. Login is shown at the address the visitor opened, so after it
 * they are on that screen.
 */
function Root() {
  const me = useQuery(meQuery);
  const loggedOut = me.error instanceof ApiError && me.error.status === 401;
  const setup = useQuery({
    queryKey: ["setup"],
    queryFn: () => api<SetupStatus>("GET", "/api/v1/setup"),
    enabled: loggedOut,
  });
  if (loggedOut && setup.data)
    return setup.data.needed ? <Onboarding /> : <Login />;
  // Onboarding step 2 comes before any other screen, for a user who has not chosen both yet; the Prices step
  // comes after it, and a refetch of the user must not leave it.
  if (!loggedOut && me.data)
    return me.data.homeCurrency && me.data.timeZone && !pricesOpen() ? (
      <Shell />
    ) : (
      <OnboardingPreferences />
    );
  // A 401 from /me is no error: it shows Login once setup answers.
  if ((me.isError && !loggedOut) || setup.isError)
    return (
      <AuthPage
        appName={t("app.name")}
        logoSrc="/icon.svg"
        title={t("app.name")}
      >
        <Stack gap="md">
          <Text>{t("section.error")}</Text>
          <Button onPress={() => (loggedOut ? setup.refetch() : me.refetch())}>
            {t("section.retry")}
          </Button>
        </Stack>
      </AuthPage>
    );
  return null; // loading, which is short; the design wants no full-screen spinner
}

function Shell() {
  const path = usePath();
  // Home, Wealth, Holdings, the navigation entries of the plugins the user enabled (by plugin name and then entry
  // name), then Settings; Home, Wealth, Holdings and Settings alone until they are loaded, or when they cannot be.
  const navigation = useQuery(pluginUIQuery).data?.navigation ?? [];
  const tabs: AppShellTab[] = [
    home,
    wealth,
    holdings,
    ...navigation.map(
      (e): Tab => ({
        to: `/plugins/${encodeURIComponent(e.pluginId)}/${encodeURIComponent(e.entry)}`,
        label: e.label,
        icon: "puzzle",
      }),
    ),
    settings,
  ].map((tab) => ({
    ...tab,
    current:
      path === tab.to ||
      path.startsWith(`${tab.to}/`) ||
      (tab.to === "/" && underHome.test(path)) ||
      (tab.to === "/wealth" && underWealth.test(path)),
  }));
  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem("nav.collapsed") === "1",
  );
  let screen: ReactNode = <NotFound />;
  for (const [pattern, render] of screens) {
    const params = match(pattern, path);
    if (params) {
      screen = render(params);
      break;
    }
  }
  const toggle = () => {
    localStorage.setItem("nav.collapsed", collapsed ? "0" : "1");
    setCollapsed(!collapsed);
  };
  return (
    <AppShell
      navLabel={t("nav.label")}
      tabs={tabs}
      collapsed={collapsed}
      onToggleCollapsed={toggle}
      collapseLabel={t("nav.collapse")}
      expandLabel={t("nav.expand")}
      wide={path === "/" || path === "/wealth"}
    >
      {screen}
    </AppShell>
  );
}
