import type { Example } from "#internal/examples";
import { PiggyBankProvider } from "./PiggyBankProvider";

export const examples: Example[] = [
  {
    name: "With its children",
    render: () => (
      <PiggyBankProvider
        navigate={() => {}}
        labels={{
          back: "Back",
          backTo: (name) => `Back to ${name}`,
          breadcrumb: "Breadcrumb",
          close: "Close",
          more: "More",
          loading: "Loading",
          error: "This could not be loaded just now.",
          retry: "Retry",
          seeAll: "See all",
        }}
      >
        <span>
          A screen's content, with the provider's navigation and labels.
        </span>
      </PiggyBankProvider>
    ),
  },
];
