// @vitest-environment happy-dom

import { PiggyBankProvider, pluginSpecs } from "@grodt/piggybank";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { t } from "./messages";
import { PluginFrame } from "./PluginView";

const viewState = vi.hoisted(() => ({
  nodes: [] as { type: string; props: Record<string, unknown> }[],
}));

vi.mock("./api", () => {
  class ApiError extends Error {
    status = 500;
  }
  return {
    ApiError,
    api: async (_method: string, path: string) => {
      if (path.includes("/views/")) return { nodes: viewState.nodes };
      if (path === "/api/v1/me") return { locale: "en-GB" };
      return { items: [] };
    },
    newKey: () => "equivalence-key",
  };
});

/** Every component's catalogue examples, keyed by component name. */
type CatalogueExample = { name: string; render: () => ReactNode };
const exampleModules = import.meta.glob<{ examples: CatalogueExample[] }>(
  "../piggybank/src/components/*/*.examples.tsx",
  { eager: true },
);
const examplesByComponent: Record<string, CatalogueExample[]> = {};
for (const [path, mod] of Object.entries(exampleModules)) {
  const component = path.split("/").at(-2) ?? path;
  examplesByComponent[component] = mod.examples;
}

/** The labels the app gives PiggyBank, as in App. */
const labels = {
  back: t("detail.back"),
  backTo: (name: string) => t("detail.backTo", { name }),
  breadcrumb: t("detail.breadcrumb"),
  close: t("sheet.close"),
  more: t("detail.more"),
  loading: t("section.loading"),
  error: t("section.error"),
  retry: t("section.retry"),
  seeAll: t("rows.seeAll"),
};

const wrap = (ui: ReactNode) => (
  <PiggyBankProvider navigate={() => {}} labels={labels}>
    {ui}
  </PiggyBankProvider>
);

const collapse = (s: string | null | undefined) =>
  (s ?? "").replace(/\s+/g, " ").trim();

const roleNames = [
  "button",
  "link",
  "heading",
  "list",
  "listitem",
  "region",
  "img",
  "switch",
  "radio",
  "group",
  "dialog",
] as const;

/** A tree's text and, in document order, each tracked role's [role, accessible name] pairs. */
function snapshot(root: HTMLElement) {
  const byRole: Record<string, [string, string][]> = {};
  for (const role of roleNames) {
    let elements: HTMLElement[] = [];
    try {
      elements = within(root).getAllByRole(role) as HTMLElement[];
    } catch {
      elements = [];
    }
    byRole[role] = elements.map((el) => {
      const ariaLabel = el.getAttribute("aria-label");
      let name: string;
      if (ariaLabel !== null) {
        name = ariaLabel;
      } else if (el.getAttribute("aria-labelledby")) {
        name = (el.getAttribute("aria-labelledby") ?? "")
          .split(/\s+/)
          .filter(Boolean)
          .map((id) => el.ownerDocument.getElementById(id)?.textContent ?? "")
          .join(" ");
      } else {
        name = el.textContent ?? "";
      }
      return [role, collapse(name)];
    });
  }
  return { text: collapse(root.textContent), byRole };
}

const rows = Object.values(pluginSpecs)
  .filter((spec) => spec.example !== undefined)
  .sort((a, b) => (a.component < b.component ? -1 : 1))
  .map((spec) => ({ component: spec.component, spec }));

afterEach(cleanup);

test.each(rows)(
  "$component draws the same as its catalogue example through the plugin tree",
  async ({ component, spec }) => {
    const example = (examplesByComponent[component] ?? []).find(
      (e) => e.name === spec.example?.name,
    );
    expect(
      example,
      `${component}: no catalogue example ${spec.example?.name}`,
    ).toBeDefined();
    if (!example || !spec.example) return;

    const catalogue = render(wrap(example.render()));
    const expected = snapshot(catalogue.container);
    catalogue.unmount();

    // TreeView is not exported and PluginView.tsx is outside this task's paths, so the node is
    // drawn through PluginFrame in its page chrome: the same TreeView, with run, submit and type
    // doing nothing (nothing here clicks or types) and busy false, under a Stack holding only the
    // nodes. The frame's closed sheet overlays sit outside that Stack.
    viewState.nodes = [spec.example.node];
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const plugin = render(
      <QueryClientProvider client={client}>
        {wrap(
          <PluginFrame
            chrome="page"
            pluginId="equivalence"
            plugin="Equivalence"
            view="example"
            params={{}}
          />,
        )}
      </QueryClientProvider>,
    );
    await waitFor(() => {
      expect(
        plugin.container.querySelector('[aria-label="Loading"]'),
      ).toBeNull();
    });
    const stack = plugin.container.firstElementChild;
    expect(
      stack,
      `${component}: the plugin frame drew no stack`,
    ).not.toBeNull();
    const actual = snapshot(stack as HTMLElement);
    plugin.unmount();
    expect(
      actual,
      `${component}:\ncatalogue ${JSON.stringify(expected)}\nplugin ${JSON.stringify(actual)}`,
    ).toEqual(expected);
  },
);
