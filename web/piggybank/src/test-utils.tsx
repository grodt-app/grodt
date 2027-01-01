import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { PiggyBankProvider } from "./components/PiggyBankProvider/PiggyBankProvider";
import type { PiggyBankLabels } from "./internal/context";

/** The labels a screen shows in English; tests render through these. */
const labels: PiggyBankLabels = {
  back: "Back",
  backTo: (name) => `Back to ${name}`,
  breadcrumb: "Breadcrumb",
  close: "Close",
  more: "More",
  loading: "Loading",
  error: "This could not be loaded just now.",
  retry: "Retry",
  seeAll: "See all",
};

/** Renders `ui` below a provider, so a component that needs the provider has one, a rerender too. */
export function renderWithProvider(
  ui: ReactNode,
  { navigate = () => {} }: { navigate?: (to: string) => void } = {},
) {
  return render(ui, {
    wrapper: ({ children }) => (
      <PiggyBankProvider navigate={navigate} labels={labels}>
        {children}
      </PiggyBankProvider>
    ),
  });
}
