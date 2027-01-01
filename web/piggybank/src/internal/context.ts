import { createContext, useContext } from "react";

/** The shared chrome labels of a screen, supplied by its `PiggyBankProvider`. */
export type PiggyBankLabels = {
  back: string;
  backTo: (name: string) => string;
  breadcrumb: string;
  close: string;
  more: string;
  loading: string;
  error: string;
  retry: string;
  seeAll: string;
};

/** What the provider gives every component below it: navigation and the shared labels. */
export type PiggyBankContextValue = {
  navigate: (to: string) => void;
  labels: PiggyBankLabels;
};

export const PiggyBankContext = createContext<PiggyBankContextValue | null>(
  null,
);

const outside = "PiggyBank components need a PiggyBankProvider above them.";

function usePiggyBank(): PiggyBankContextValue {
  const value = useContext(PiggyBankContext);
  if (!value) throw new Error(outside);
  return value;
}

/** The provider's `navigate`, for following an app address without a page load. */
export function useNavigate(): (to: string) => void {
  return usePiggyBank().navigate;
}

/** The provider's shared labels. */
export function useLabels(): PiggyBankLabels {
  return usePiggyBank().labels;
}
