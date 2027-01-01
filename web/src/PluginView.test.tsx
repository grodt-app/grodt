// @vitest-environment happy-dom

import { PiggyBankProvider } from "@grodt/piggybank";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeAll, beforeEach, expect, test, vi } from "vitest";
import { t } from "./messages";
import { todayIn } from "./money";
import { PluginFrame } from "./PluginView";

/** One node of a view, as the server sends it. */
type TestNode = { type: string; props: Record<string, unknown> };

const state = vi.hoisted(() => ({
  views: {} as Record<string, TestNode[]>,
  viewCalls: [] as {
    view: string;
    values: Record<string, string> | null;
  }[],
  actionCalls: [] as {
    name: string;
    values: Record<string, string> | null;
  }[],
  onAction: null as ((name: string) => unknown) | null,
  accounts: [] as { id: string; name: string; brokerageId: string }[],
  brokerages: [] as { id: string; name: string }[],
  portfolios: [] as { id: string; name: string }[],
}));

vi.mock("./api", () => {
  class ApiError extends Error {
    status = 500;
  }
  return {
    ApiError,
    api: async (_method: string, path: string, body?: unknown) => {
      const sent = (body ?? {}) as {
        values?: Record<string, string> | null;
      };
      if (path.includes("/views/")) {
        const view = decodeURIComponent(path.split("/views/").at(-1) ?? "");
        state.viewCalls.push({ view, values: sent.values ?? null });
        return { nodes: state.views[view] ?? [] };
      }
      if (path.includes("/actions/")) {
        const name = decodeURIComponent(path.split("/actions/").at(-1) ?? "");
        state.actionCalls.push({ name, values: sent.values ?? null });
        if (state.onAction) return await state.onAction(name);
        return { type: "message", text: "ok" };
      }
      if (path === "/api/v1/me") return { locale: "en-GB", timeZone: "UTC" };
      if (path === "/api/v1/accounts") return { items: state.accounts };
      if (path === "/api/v1/brokerages") return { items: state.brokerages };
      if (path === "/api/v1/portfolios") return { items: state.portfolios };
      return { items: [] };
    },
    newKey: () => "test-key",
  };
});

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute("open");
  };
});

beforeEach(() => {
  // happy-dom's selector engine does not answer :invalid; answer it from the form's constraint validation.
  const matches = HTMLFormElement.prototype.matches;
  vi.spyOn(HTMLFormElement.prototype, "matches").mockImplementation(function (
    this: HTMLFormElement,
    selector: string,
  ) {
    if (selector === ":invalid") return !this.checkValidity();
    return matches.call(this, selector);
  });
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  state.views = {};
  state.viewCalls.length = 0;
  state.actionCalls.length = 0;
  state.onAction = null;
  state.accounts.length = 0;
  state.brokerages.length = 0;
  state.portfolios.length = 0;
});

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

/** Renders a plugin frame, as the app does, with the mocked api readable in state. */
function renderFrame(
  chrome: "frame" | "page" = "frame",
  view = "main",
  title?: string,
) {
  const client = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  return render(
    <QueryClientProvider client={client}>
      {wrap(
        <PluginFrame
          chrome={chrome}
          pluginId="test-plugin"
          plugin="Test plugin"
          view={view}
          params={{}}
          title={title}
        />,
      )}
    </QueryClientProvider>,
  );
}

/** One text value, as the server writes words. */
const w = (text: string) => [{ text }];

/** A node, with its props. */
const node = (type: string, props: Record<string, unknown> = {}): TestNode => ({
  type,
  props,
});

/** A target, with nulls where a case sets nothing. */
const target = (partial: {
  view?: string | null;
  action?: string | null;
  sheet?: string | null;
  confirm?: {
    title: string;
    line: string;
    label: string;
  } | null;
}) => ({
  view: null,
  action: null,
  params: {},
  sheet: null,
  confirm: null,
  ...partial,
});

test("a button with a confirmation opens it first, and only confirming calls the action", async () => {
  state.views = {
    main: [
      node("Button", {
        children: w("Delete thing"),
        onPress: target({
          action: "delete",
          confirm: {
            title: "Delete it?",
            line: "It goes away for good.",
            label: "Delete it",
          },
        }),
      }),
    ],
  };
  state.onAction = () => ({ type: "message", text: "Deleted" });
  renderFrame();
  const button = await screen.findByRole("button", { name: "Delete thing" });

  fireEvent.click(button);
  const dialog = await screen.findByRole("dialog", { name: "Delete it?" });
  expect(within(dialog).getByText("It goes away for good.")).toBeTruthy();
  expect(
    within(dialog).getByRole("button", { name: "Delete it" }),
  ).toBeTruthy();

  // Cancelling, closing the sheet without confirming, calls nothing.
  fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
  expect(state.actionCalls).toEqual([]);
  await waitFor(() => {
    expect(screen.queryByRole("dialog", { name: "Delete it?" })).toBeNull();
  });

  fireEvent.click(button);
  const again = await screen.findByRole("dialog", { name: "Delete it?" });
  fireEvent.click(within(again).getByRole("button", { name: "Delete it" }));
  await waitFor(() => {
    expect(state.actionCalls.map((c) => c.name)).toEqual(["delete"]);
  });
  expect(await screen.findByText("Deleted")).toBeTruthy();
});

test("a button opening a view in a sheet shows it titled, and its form answering close closes the sheet and reloads the first view", async () => {
  state.views = {
    main: [
      node("Button", {
        children: w("Open edit"),
        onPress: target({ view: "edit", sheet: "Edit" }),
      }),
    ],
    edit: [
      node("Text", { children: w("Editing the thing") }),
      node("Form", {
        onSubmit: target({ action: "save" }),
        children: [
          node("TextField", { name: "note", label: w("Note") }),
          node("Submit", { children: w("Save") }),
        ],
      }),
    ],
  };
  state.onAction = (name) =>
    name === "save" ? { type: "close" } : { type: "message", text: "ok" };
  renderFrame();
  fireEvent.click(await screen.findByRole("button", { name: "Open edit" }));

  const dialog = await screen.findByRole("dialog", { name: "Edit" });
  expect(await within(dialog).findByText("Editing the thing")).toBeTruthy();
  const mainCalls = () =>
    state.viewCalls.filter((c) => c.view === "main").length;
  const before = mainCalls();
  expect(before).toBeGreaterThan(0);

  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog", { name: "Edit" })).toBeNull();
  });
  await waitFor(() => {
    expect(mainCalls()).toBeGreaterThan(before);
  });
  expect(state.actionCalls.map((c) => c.name)).toEqual(["save"]);
});

test("a form whose submit opens a view in a sheet calls that view with the typed values", async () => {
  state.views = {
    main: [
      node("Form", {
        onSubmit: target({ view: "next", sheet: "Next" }),
        children: [
          node("TextField", { name: "note", label: w("Note") }),
          node("Submit", { children: w("Continue") }),
        ],
      }),
    ],
    next: [node("Text", { children: w("Next view body") })],
  };
  renderFrame();
  const field = await screen.findByLabelText("Note");
  fireEvent.change(field, { target: { value: "typed words" } });
  fireEvent.click(await screen.findByRole("button", { name: "Continue" }));

  const dialog = await screen.findByRole("dialog", { name: "Next" });
  expect(await within(dialog).findByText("Next view body")).toBeTruthy();
  await waitFor(() => {
    const calls = state.viewCalls.filter((c) => c.view === "next");
    expect(calls.length).toBeGreaterThan(0);
    expect(calls.at(-1)?.values).toEqual({ note: "typed words" });
  });
});

test("page chrome: a pushed view headed by a PageHeader shows the trail, whose crumb returns to the first view", async () => {
  state.views = {
    main: [
      node("Button", {
        children: w("Open detail"),
        onPress: target({ view: "detail" }),
      }),
      node("Text", { children: w("First view body") }),
    ],
    detail: [
      node("PageHeader", { title: w("Detail title") }),
      node("Text", { children: w("Detail body") }),
    ],
  };
  renderFrame("page", "main", "Probe");
  expect(await screen.findByText("First view body")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "Open detail" }));
  expect(await screen.findByText("Detail body")).toBeTruthy();

  const crumbs = screen.getByRole("navigation", { name: "Breadcrumb" });
  expect(within(crumbs).getAllByRole("button")).toHaveLength(1);
  const crumb = within(crumbs).getByRole("button", { name: "Probe" });
  expect(screen.getByRole("button", { name: "Back to Probe" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Back" })).toBeNull();

  fireEvent.click(crumb);
  await waitFor(() => {
    expect(screen.queryByText("Detail body")).toBeNull();
  });
  expect(await screen.findByText("First view body")).toBeTruthy();
});

test("page chrome: a first view without a PageHeader is headed by the host's PageHeader", async () => {
  state.views = {
    main: [node("Text", { children: w("First view body") })],
  };
  renderFrame("page", "main", "Probe");
  expect(await screen.findByText("First view body")).toBeTruthy();

  const banner = screen.getByRole("banner");
  expect(
    within(banner).getByRole("heading", { level: 1, name: "Probe" }),
  ).toBeTruthy();
});

test("page chrome: a pushed view without a PageHeader gets the host's header with the trail", async () => {
  state.views = {
    main: [
      node("Button", {
        children: w("Open detail"),
        onPress: target({ view: "detail" }),
      }),
      node("Text", { children: w("First view body") }),
    ],
    detail: [node("Text", { children: w("Detail body") })],
  };
  renderFrame("page", "main", "Probe");
  expect(await screen.findByText("First view body")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "Open detail" }));
  expect(await screen.findByText("Detail body")).toBeTruthy();

  expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Back to Probe" }));
  await waitFor(() => {
    expect(screen.queryByText("Detail body")).toBeNull();
  });
  expect(await screen.findByText("First view body")).toBeTruthy();
});

test("frame chrome: the same view shows the frame's Back and no onBack chevron", async () => {
  state.views = {
    main: [
      node("Button", {
        children: w("Open detail"),
        onPress: target({ view: "detail" }),
      }),
      node("Text", { children: w("First view body") }),
    ],
    detail: [
      node("PageHeader", { title: w("Detail title") }),
      node("Text", { children: w("Detail body") }),
    ],
  };
  renderFrame("frame");
  expect(await screen.findByText("First view body")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "Open detail" }));
  expect(await screen.findByText("Detail body")).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Detail title" })).toBeTruthy();

  const backs = screen.getAllByRole("button", { name: "Back" });
  expect(backs).toHaveLength(1);
  // The one Back is the frame's text button; a PageHeader chevron would be empty.
  expect(backs[0].textContent.trim()).toBe("Back");
});

test("while an action is pending, a row and a menu item with action targets call nothing more", async () => {
  let resolveSlow: (result: unknown) => void = () => {};
  state.views = {
    main: [
      node("Button", {
        children: w("Start slow"),
        onPress: target({ action: "slow" }),
      }),
      node("GroupRow", {
        label: w("Row action"),
        onPress: target({ action: "row" }),
      }),
      node("Menu", {
        items: [
          { label: w("Menu action"), onSelect: target({ action: "menu" }) },
        ],
      }),
    ],
  };
  state.onAction = (name) =>
    name === "slow"
      ? new Promise<unknown>((resolve) => {
          resolveSlow = resolve;
        })
      : { type: "message", text: "unexpected" };
  renderFrame();

  fireEvent.click(await screen.findByRole("button", { name: "Start slow" }));
  await waitFor(() => {
    expect(state.actionCalls.map((c) => c.name)).toEqual(["slow"]);
  });

  fireEvent.click(screen.getByRole("button", { name: "Row action" }));
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  fireEvent.click(await screen.findByRole("button", { name: "Menu action" }));
  await waitFor(() => {
    expect(state.actionCalls.map((c) => c.name)).toEqual(["slow"]);
  });

  resolveSlow({ type: "message", text: "Slow done" });
  expect(await screen.findByText("Slow done")).toBeTruthy();
  expect(state.actionCalls.map((c) => c.name)).toEqual(["slow"]);
});

/** Renders one field in a form, interacts with it, saves, and returns the values the action was sent. */
async function sentFromForm(
  fieldNode: TestNode,
  grouped: boolean,
  interact: (grouped: boolean) => Promise<void> | void,
) {
  const field = grouped ? node("Group", { children: [fieldNode] }) : fieldNode;
  state.views = {
    main: [
      node("Form", {
        onSubmit: target({ action: "save" }),
        children: [field, node("Submit", { children: w("Save") })],
      }),
    ],
  };
  const view = renderFrame();
  await interact(grouped);
  fireEvent.click(await screen.findByRole("button", { name: "Save" }));
  await waitFor(() => {
    expect(state.actionCalls.map((c) => c.name)).toEqual(["save"]);
  });
  const values = state.actionCalls[0].values;
  view.unmount();
  state.views = {};
  state.actionCalls.length = 0;
  return values;
}

/** A day's full name in en-GB, as the calendar names its day buttons. */
const fullDay = (day: string) =>
  new Intl.DateTimeFormat("en-GB", {
    dateStyle: "full",
    timeZone: "UTC",
  }).format(new Date(`${day}T00:00:00Z`));

/** One field type drawn as a GroupRow in a Group, and the interaction that changes its value. */
type RowCase = {
  name: string;
  field: TestNode;
  want: Record<string, string>;
  setup?: () => void;
  interact: (grouped: boolean) => Promise<void> | void;
};

const rowCases: RowCase[] = [
  {
    name: "AccountField",
    field: node("AccountField", { name: "accountId", label: w("Account") }),
    want: { accountId: "a2" },
    setup: () => {
      state.brokerages = [{ id: "b1", name: "Broker" }];
      state.accounts = [
        { id: "a1", name: "Main", brokerageId: "b1" },
        { id: "a2", name: "Side", brokerageId: "b1" },
      ];
    },
    interact: async (grouped) => {
      const select = await screen.findByLabelText("Account");
      expect(select.closest('[data-pressable="true"]') !== null).toBe(grouped);
      fireEvent.change(select, { target: { value: "a2" } });
    },
  },
  {
    name: "SelectField",
    field: node("SelectField", {
      name: "currency",
      label: w("Currency"),
      options: [
        { value: "eur", label: w("Euro") },
        { value: "usd", label: w("Dollar") },
      ],
    }),
    want: { currency: "usd" },
    interact: async (grouped) => {
      const select = await screen.findByLabelText("Currency");
      expect(select.closest('[data-pressable="true"]') !== null).toBe(grouped);
      fireEvent.change(select, { target: { value: "usd" } });
    },
  },
  {
    name: "MoneyField",
    field: node("MoneyField", { name: "amount", label: w("Amount") }),
    want: { amount: "12.5" },
    interact: async (grouped) => {
      const input = (await screen.findByLabelText(
        "Amount",
      )) as HTMLInputElement;
      expect(input.closest('[data-pressable="true"]') !== null).toBe(grouped);
      if (grouped) {
        expect(input.inputMode).toBe("decimal");
        expect(input.placeholder).toBe("0");
      }
      fireEvent.change(input, { target: { value: "12.5" } });
    },
  },
  {
    name: "TextField",
    field: node("TextField", { name: "note", label: w("Note") }),
    want: { note: "typed" },
    interact: async (grouped) => {
      const input = (await screen.findByLabelText("Note")) as HTMLInputElement;
      expect(input.closest('[data-pressable="true"]') !== null).toBe(grouped);
      if (grouped) expect(input.maxLength).toBe(500);
      fireEvent.change(input, { target: { value: "typed" } });
    },
  },
  {
    name: "DateField",
    field: node("DateField", {
      name: "date",
      label: w("Date"),
      defaultValue: "2026-11-24",
    }),
    want: { date: "2026-11-20" },
    interact: async () => {
      const pill = await screen.findByRole("button", { name: /^Date / });
      expect(pill.getAttribute("aria-expanded")).toBe("false");
      fireEvent.click(pill);
      fireEvent.click(
        screen.getByRole("button", { name: fullDay("2026-11-20") }),
      );
    },
  },
  {
    name: "Switch",
    field: node("Switch", { name: "enabled", label: w("Enabled") }),
    want: { enabled: "true" },
    interact: async (grouped) => {
      const control = await screen.findByRole("switch", { name: "Enabled" });
      expect(control.closest('[data-pressable="true"]') !== null).toBe(grouped);
      fireEvent.click(control);
    },
  },
];

test.each(rowCases)(
  "$name in a Group is a row whose change sends the same value as outside it",
  async ({ field, want, setup, interact }) => {
    setup?.();
    const outside = await sentFromForm(field, false, interact);
    const grouped = await sentFromForm(field, true, interact);
    expect(outside).toEqual(want);
    expect(grouped).toEqual(outside);
  },
);

test("an error shows at its row in a Group", async () => {
  state.views = {
    main: [
      node("Form", {
        onSubmit: target({ action: "save" }),
        children: [
          node("Group", {
            children: [node("TextField", { name: "note", label: w("Note") })],
          }),
          node("Submit", { children: w("Save") }),
        ],
      }),
    ],
  };
  state.onAction = () => ({
    type: "fieldErrors",
    fields: { note: "That note is too long." },
  });
  renderFrame();
  const input = await screen.findByLabelText("Note");
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(await screen.findByText("That note is too long.")).toBeTruthy();
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(input.closest('[data-pressable="true"]')).not.toBeNull();
});

test("a portfolio field row is missing while the user has no portfolios", async () => {
  state.portfolios = [];
  state.views = {
    main: [
      node("Form", {
        onSubmit: target({ action: "save" }),
        children: [
          node("Group", {
            children: [
              node("PortfolioField", {
                name: "portfolioId",
                label: w("Portfolio"),
              }),
            ],
          }),
          node("Submit", { children: w("Save") }),
        ],
      }),
    ],
  };
  renderFrame();
  expect(await screen.findByRole("button", { name: "Save" })).toBeTruthy();
  expect(screen.queryByLabelText("Portfolio")).toBeNull();
});

test("a portfolio field in a Group is a row that sends the chosen portfolio", async () => {
  state.portfolios = [
    { id: "p1", name: "Main" },
    { id: "p2", name: "Side" },
  ];
  const values = await sentFromForm(
    node("PortfolioField", { name: "portfolioId", label: w("Portfolio") }),
    true,
    async () => {
      const select = (await screen.findByLabelText(
        "Portfolio",
      )) as HTMLSelectElement;
      expect(select.closest('[data-pressable="true"]')).not.toBeNull();
      expect(select.value).toBe("");
      fireEvent.change(select, { target: { value: "p2" } });
    },
  );
  expect(values).toEqual({ portfolioId: "p2" });
});

test("a MoneyField outside a Group is unchanged", async () => {
  state.views = {
    main: [
      node("Form", {
        children: [
          node("MoneyField", {
            name: "amount",
            label: w("Amount"),
            hint: w("In the user's format."),
            defaultValue: "12.50",
          }),
        ],
      }),
    ],
  };
  renderFrame();
  const input = (await screen.findByLabelText("Amount")) as HTMLInputElement;
  expect(input.id).toBe("field-plugin-amount");
  expect(input.closest('[data-pressable="true"]')).toBeNull();
  expect(screen.getByText("In the user's format.")).toBeTruthy();
});

test("an AmountField in a live form calls the view again with its value", async () => {
  state.views = {
    main: [
      node("Form", {
        onChange: true,
        children: [
          node("AmountField", {
            name: "amount",
            label: w("Amount"),
            defaultValue: "10",
          }),
        ],
      }),
    ],
  };
  renderFrame();
  const input = (await screen.findByLabelText("Amount")) as HTMLInputElement;
  expect(input.value).toBe("10");
  input.focus();
  fireEvent.change(input, { target: { value: "25.5" } });
  await waitFor(
    () => {
      expect(state.viewCalls.some((c) => c.values?.amount === "25.5")).toBe(
        true,
      );
    },
    { timeout: 2000 },
  );
  expect(document.activeElement).toBe(input);
});

test("a date picked in a Group row's calendar is sent as YYYY-MM-DD", async () => {
  const values = await sentFromForm(
    node("DateField", {
      name: "date",
      label: w("Date"),
      defaultValue: "2026-11-24",
    }),
    true,
    async () => {
      fireEvent.click(await screen.findByRole("button", { name: /^Date / }));
      fireEvent.click(
        screen.getByRole("button", { name: fullDay("2026-11-20") }),
      );
    },
  );
  expect(values).toEqual({ date: "2026-11-20" });
});

test("required MoneyField and TextField rows are required inputs", async () => {
  state.views = {
    main: [
      node("Form", {
        children: [
          node("Group", {
            children: [
              node("MoneyField", {
                name: "amount",
                label: w("Amount"),
                required: true,
              }),
              node("TextField", {
                name: "note",
                label: w("Note"),
                required: true,
              }),
            ],
          }),
        ],
      }),
    ],
  };
  renderFrame();
  const amount = (await screen.findByLabelText("Amount")) as HTMLInputElement;
  const note = (await screen.findByLabelText("Note")) as HTMLInputElement;
  expect(amount.required).toBe(true);
  expect(note.required).toBe(true);
});

test("a date without a starting value in a Group is the empty calendar row", async () => {
  state.views = {
    main: [
      node("Form", {
        children: [
          node("Group", {
            children: [
              node("DateField", {
                name: "date",
                label: w("Date"),
              }),
            ],
          }),
        ],
      }),
    ],
  };
  renderFrame();
  expect(
    await screen.findByRole("button", { name: "Date Choose a date" }),
  ).toBeTruthy();
  expect(document.querySelector('input[type="date"]')).toBeNull();
});

test("a date outside a Group is a calendar row in a group of its own", async () => {
  state.views = {
    main: [
      node("Form", {
        children: [
          node("DateField", {
            name: "date",
            label: w("Date"),
            defaultValue: "2026-11-24",
          }),
        ],
      }),
    ],
  };
  renderFrame();
  expect(await screen.findByRole("button", { name: /^Date / })).toBeTruthy();
  expect(document.querySelector('input[type="date"]')).toBeNull();
});

test("a required date left empty keeps the submit button disabled until a day is picked", async () => {
  state.views = {
    main: [
      node("Form", {
        onSubmit: target({ action: "save" }),
        children: [
          node("DateField", {
            name: "date",
            label: w("Date"),
            required: true,
          }),
          node("Submit", { children: w("Save") }),
        ],
      }),
    ],
  };
  renderFrame();
  const save = (await screen.findByRole("button", {
    name: "Save",
  })) as HTMLButtonElement;
  expect(save.disabled).toBe(true);
  fireEvent.click(
    await screen.findByRole("button", { name: "Date Choose a date" }),
  );
  const shown = todayIn("UTC");
  const day = `${shown.slice(0, 8)}01`;
  fireEvent.click(screen.getByRole("button", { name: fullDay(day) }));
  await waitFor(() => expect(save.disabled).toBe(false));
});

test("picking a day in the empty row sends it", async () => {
  const shown = todayIn("UTC");
  const day = `${shown.slice(0, 8)}01`;
  const values = await sentFromForm(
    node("DateField", { name: "date", label: w("Date") }),
    false,
    async () => {
      fireEvent.click(
        await screen.findByRole("button", { name: "Date Choose a date" }),
      );
      fireEvent.click(screen.getByRole("button", { name: fullDay(day) }));
    },
  );
  expect(values).toEqual({ date: day });
});

test("a DateField row shows its starting day again after an action answers refresh", async () => {
  state.views = {
    main: [
      node("Form", {
        onSubmit: target({ action: "save" }),
        children: [
          node("Group", {
            children: [
              node("DateField", {
                name: "date",
                label: w("Date"),
                defaultValue: "2026-11-24",
              }),
            ],
          }),
          node("Submit", { children: w("Save") }),
        ],
      }),
    ],
  };
  state.onAction = () => ({ type: "refresh" });
  renderFrame();
  const pill = await screen.findByRole("button", { name: /^Date / });
  const started = pill.textContent;
  fireEvent.click(pill);
  fireEvent.click(screen.getByRole("button", { name: fullDay("2026-11-20") }));
  expect(screen.getByRole("button", { name: /^Date / }).textContent).not.toBe(
    started,
  );
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => {
    expect(screen.getByRole("button", { name: /^Date / }).textContent).toBe(
      started,
    );
  });
  expect(
    (document.querySelector('input[name="plugin-date"]') as HTMLInputElement)
      .value,
  ).toBe("2026-11-24");
});
