// @vitest-environment happy-dom
import { cleanup, fireEvent, render, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { PiggyBankProvider } from "../components/PiggyBankProvider/PiggyBankProvider";
import type { PiggyBankLabels } from "./context";
import { useLinkClick } from "./navigate";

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

afterEach(cleanup);

function provider(navigate: (to: string) => void) {
  return ({ children }: { children: ReactNode }) => (
    <PiggyBankProvider navigate={navigate} labels={labels}>
      {children}
    </PiggyBankProvider>
  );
}

function link(navigate: (to: string) => void) {
  const { result } = renderHook(() => useLinkClick("/settings"), {
    wrapper: provider(navigate),
  });
  const { container } = render(
    <a href="/settings" onClick={result.current}>
      Settings
    </a>,
  );
  return container.querySelector("a") as HTMLAnchorElement;
}

test("a plain click prevents the page load and navigates", () => {
  const navigate = vi.fn();
  const anchor = link(navigate);
  const prevented = fireEvent.click(anchor) === false;
  expect(navigate).toHaveBeenCalledWith("/settings");
  expect(prevented).toBe(true);
});

test("a modified click keeps the browser's own behaviour", () => {
  const navigate = vi.fn();
  const anchor = link(navigate);
  fireEvent.click(anchor, { ctrlKey: true });
  expect(navigate).not.toHaveBeenCalled();
});
