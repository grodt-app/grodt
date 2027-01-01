import type { ReactNode } from "react";
import { PiggyBankContext, type PiggyBankLabels } from "#internal/context";

export type PiggyBankProviderProps = {
  navigate: (to: string) => void;
  labels: PiggyBankLabels;
  children: ReactNode;
};

/** Gives the components below it the app's navigation and its shared labels. */
export function PiggyBankProvider({
  navigate,
  labels,
  children,
}: PiggyBankProviderProps) {
  return (
    <PiggyBankContext value={{ navigate, labels }}>{children}</PiggyBankContext>
  );
}
