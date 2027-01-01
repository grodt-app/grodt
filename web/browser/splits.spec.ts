import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Locator, type Page, test } from "@playwright/test";
import type { Account, Brokerage, Transaction } from "../src/api.gen";
import { enableMarket, marketDir } from "./market";
import { logIn } from "./session";
import { saveShot, shot } from "./shot";

// Stock splits in the browser: the whole path from a provider's split or a user's split to what the user
// answers and sees.

test.beforeEach(({ page }) => logIn(page.request));

// Named fonts because plain monospace is narrower in the dev container than on CI; these two are equally wide and one
// is on each machine.
const wideFontStyle =
  '* { font-family: "Liberation Mono", "DejaVu Sans Mono", monospace !important; }';

// A constructed stylesheet, as the server's Content-Security-Policy blocks an injected style element.
async function withWideFont(page: Page, check: () => Promise<void>) {
  await page.evaluate((css) => {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(css);
    (window as unknown as { wideFontSheet?: CSSStyleSheet }).wideFontSheet =
      sheet;
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  }, wideFontStyle);
  try {
    await check();
  } finally {
    await page.evaluate(() => {
      const w = window as unknown as { wideFontSheet?: CSSStyleSheet };
      if (w.wideFontSheet) {
        document.adoptedStyleSheets = document.adoptedStyleSheets.filter(
          (s) => s !== w.wideFontSheet,
        );
        delete w.wideFontSheet;
      }
    });
  }
}

/** The box of a locator's text, rather than its element's box, which a squeezed row can shrink to nothing. */
const textBox = (locator: Locator) =>
  locator.evaluate((el) => {
    const r = document.createRange();
    r.selectNodeContents(el);
    const box = r.getBoundingClientRect();
    return { x: box.x, y: box.y, width: box.width, height: box.height };
  });

/** Checks that the page fits its viewport, naming every element past its right edge when it does not. */
async function expectFits(page: Page) {
  const { fits, width, scrollWidth, past } = await page.evaluate(() => ({
    fits: document.documentElement.scrollWidth <= window.innerWidth,
    width: window.innerWidth,
    scrollWidth: document.documentElement.scrollWidth,
    past: [...document.querySelectorAll("*")]
      .map((el) => ({ el, box: el.getBoundingClientRect() }))
      .filter(({ box }) => box.right > window.innerWidth)
      .map(({ el, box }) => {
        const text = (el.textContent ?? "").trim().slice(0, 60);
        return `${el.tagName.toLowerCase()} ${JSON.stringify(text)} left ${Math.round(box.left)} right ${Math.round(box.right)}`;
      }),
  }));
  expect(
    fits,
    `${width}px viewport, page ${scrollWidth}px wide; past: ${past.join("; ")}`,
  ).toBe(true);
}

/** Saves the page at 390 and 1280 wide, and at 390 checks that nothing scrolls sideways. */
async function capture(page: Page, what: string, fullPage = true) {
  for (const width of [390, 1280] as const) {
    await page.setViewportSize({ width, height: width === 390 ? 844 : 1800 });
    if (width === 390) {
      await expectFits(page);
      await withWideFont(page, () => expectFits(page));
    }
    await shot(page, `splits-${what}-${width}`, fullPage);
  }
}

/** Creates an equity with the binary's command, as holdings.spec.ts does, and returns its id. */
const createInstrument = (symbol: string, name: string) =>
  execFileSync(
    process.env.GRODT_BIN ?? "",
    ["create-instrument", "equity", symbol, "XETR", "EUR", name],
    { encoding: "utf8" },
  ).trim();

/** Adds an equity through the API, which also queues the prices job, and returns its id. */
async function addEquity(page: Page, symbol: string, name: string) {
  const res = await page.request.post("/api/v1/instruments", {
    data: { symbol, exchange: "XETR", currency: "EUR", name },
  });
  expect(res.status()).toBe(200);
  return (await res.json()).id as string;
}

/** Creates a brokerage and an EUR account in it. */
async function addAccount(
  page: Page,
  brokerageName: string,
  accountName: string,
) {
  const b: Brokerage = await (
    await page.request.post("/api/v1/brokerages", {
      data: { name: brokerageName },
    })
  ).json();
  const a: Account = await (
    await page.request.post("/api/v1/accounts", {
      data: { name: accountName, brokerageId: b.id, currency: "EUR" },
    })
  ).json();
  return a;
}

/** Posts a buy of quantity at price on date, settled from outside the account. */
async function buy(
  page: Page,
  accountId: string,
  instrumentId: string,
  date: string,
  quantity: string,
  price: string,
) {
  const res = await page.request.post("/api/v1/transactions", {
    data: {
      type: "buy",
      accountId,
      date,
      instrumentId,
      quantity,
      price,
      settlement: "external",
    },
  });
  expect(res.status()).toBe(201);
  return (await res.json()) as Transaction;
}

/**
 * Makes sure the market plugin is running with first reporting through Prices (the file splits-first is there when
 * it starts) and writes splits into that file, which its provider reads on each call.
 */
async function startSplitsMarket(page: Page, splits: string) {
  const dir = marketDir();
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "splits-first"), splits);
  const plugins = await (await page.request.get("/api/v1/plugins")).json();
  const running = plugins.items.find((p: { id: string }) => p.id === "market");
  if (!running) await enableMarket(page);
}

/** Stops a later prices run from reporting a split for an instrument that does not use the provider. */
const clearReportedSplits = () => {
  if (existsSync(marketDir()))
    writeFileSync(join(marketDir(), "splits-first"), "");
};

/** Waits until the prices job has stored the instrument's quotes. */
async function waitForQuotes(page: Page, instrumentId: string) {
  await expect
    .poll(
      async () => {
        const res = await page.request.get(
          `/api/v1/instruments/${instrumentId}/quotes`,
        );
        if (res.status() !== 200) return 0;
        return ((await res.json()).items ?? []).length as number;
      },
      { timeout: 15_000 },
    )
    .toBeGreaterThan(0);
}

test("a split is added to a holding, refused a second time the same day, edited and removed", async ({
  page,
}) => {
  clearReportedSplits();
  const instrumentId = createInstrument("SPL1", "Split One");
  const account = await addAccount(page, "Split Broker", "Split Account");
  await buy(page, account.id, instrumentId, "2024-05-10", "10", "1200");
  const url = `/holdings/${instrumentId}?accountId=${account.id}`;
  const figures = page.getByRole("region", { name: "Value" });
  const splits = page.getByRole("region", { name: "Splits" });

  await page.goto(url);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Add a split" }).click();
  let sheet = page.getByRole("dialog", { name: "Add split" });
  await sheet.getByLabel("New shares").fill("10");
  await sheet.getByLabel("for each old").fill("1");
  await capture(page, "add-sheet", false);
  await sheet.getByRole("button", { name: "Add split" }).click();
  await expect(sheet).toBeHidden();

  await expect(splits).toContainText("10:1");
  await expect(splits).toContainText("10 → 100 shares");
  await expect(figures).toContainText("Quantity100");
  await expect(figures).toContainText("Avg. price€120.00");
  await capture(page, "section");

  // A second split on the same day is refused with the split's own message.
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Add a split" }).click();
  sheet = page.getByRole("dialog", { name: "Add split" });
  await sheet.getByLabel("New shares").fill("10");
  await sheet.getByLabel("for each old").fill("1");
  await sheet.getByRole("button", { name: "Add split" }).click();
  await expect(sheet.getByRole("alert")).toHaveText(
    "There is already a split on this day.",
  );
  await capture(page, "conflict-sheet", false);
  await sheet.getByRole("button", { name: "Close" }).click();
  await expect(sheet).toBeHidden();

  // Editing it to 20:1 changes the quantity.
  await splits.getByRole("button", { name: /10:1/ }).click();
  sheet = page.getByRole("dialog", { name: "10:1 split" });
  await expect(sheet.getByLabel("New shares")).toHaveValue("10");
  await sheet.getByLabel("New shares").fill("20");
  await capture(page, "edit-sheet", false);
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();
  await expect(splits).toContainText("20:1");
  await expect(splits).toContainText("10 → 200 shares");
  await expect(figures).toContainText("Quantity200");

  // Removing it leaves the holding as it was.
  await splits.getByRole("button", { name: /20:1/ }).click();
  sheet = page.getByRole("dialog", { name: "20:1 split" });
  await sheet.getByRole("button", { name: "Remove split" }).click();
  const confirm = page.getByRole("dialog", { name: "Remove split" });
  await expect(confirm).toContainText("Remove the 20:1 split on");
  await capture(page, "remove-sheet", false);
  await confirm.getByRole("button", { name: "Remove split" }).click();
  await expect(confirm).toBeHidden();
  await expect(splits).toHaveCount(0);
  await expect(figures).toContainText("Quantity10");

  // At 390 in a wide font the Price row's title and value do not overlap.
  await page.setViewportSize({ width: 390, height: 844 });
  await withWideFont(page, async () => {
    const priceTitle = figures.getByText("Price", { exact: true });
    const priceValue = priceTitle
      .locator("xpath=../following-sibling::span")
      .first();
    const titleBox = await textBox(priceTitle);
    const valueBox = await textBox(priceValue);
    const overlap =
      titleBox.x < valueBox.x + valueBox.width &&
      valueBox.x < titleBox.x + titleBox.width &&
      titleBox.y < valueBox.y + valueBox.height &&
      valueBox.y < titleBox.y + titleBox.height;
    expect(overlap).toBe(false);
    await saveShot(page, "splits-wide-font-390");
  });
});

test("trades entered already adjusted wait at the top and on the Holdings list until corrected", async ({
  page,
}) => {
  // The probe's quotes rise with the day of the month, so a reverse split before the series gives the as-traded
  // quotes around €1,050 that show the 10:1 correction. The split is then corrected to 10:1 on 2026-11-10.
  await startSplitsMarket(page, "2026-11-02 1:10\n");
  const instrumentId = await addEquity(page, "ADJ1", "Adjusted Corp");
  const account = await addAccount(page, "Adjusted Broker", "Adjusted Account");
  await waitForQuotes(page, instrumentId);

  // A buy before the provider's split makes the split visible on the Holding screen, so its id can be read.
  const temporary = await buy(
    page,
    account.id,
    instrumentId,
    "2026-11-01",
    "1",
    "100",
  );
  const screen = await (
    await page.request.get(`/api/v1/screens/holding/${instrumentId}`)
  ).json();
  const providerSplit = screen.splits.find(
    (s: { day: string }) => s.day === "2026-11-02",
  );
  expect(providerSplit).toBeTruthy();
  const changed = await page.request.put(`/api/v1/splits/${providerSplit.id}`, {
    data: { date: "2026-11-10", newUnits: 10, oldUnits: 1 },
  });
  expect(changed.status()).toBe(200);
  expect(
    (
      await page.request.delete(`/api/v1/transactions/${temporary.id}`, {
        data: {},
      })
    ).status(),
  ).toBe(204);

  const bought = await buy(
    page,
    account.id,
    instrumentId,
    "2026-11-05",
    "100",
    "120",
  );
  const url = `/holdings/${instrumentId}?accountId=${account.id}`;
  const figures = page.getByRole("region", { name: "Value" });
  const top = page.getByRole("region", { name: "Check split" });

  await page.goto(url);
  await expect(top).toContainText("Your trades look already adjusted");
  await expect(figures).toContainText("Quantity100");
  await capture(page, "adjusted-top");

  // The Holdings list carries the badge too.
  await page.goto(`/holdings?accountId=${account.id}`);
  const row = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("link", { name: /Adjusted Corp/ });
  await expect(row).toContainText("Check split");
  await expect(row).toContainText("100 × ADJ1");
  await capture(page, "adjusted-badge");

  // The sheet lists the trade as it was entered and as it becomes.
  await page.goto(url);
  await page
    .getByRole("region", { name: "Check split" })
    .getByRole("button")
    .click();
  const sheet = page.getByRole("dialog", { name: "Check split" });
  await expect(sheet).toContainText(
    "These trades look already adjusted for the 10:1 split on 10 Nov 2026.",
  );
  await expect(sheet).toContainText("100 at €120.00 → 10 at €1,200.00");
  await capture(page, "adjusted-sheet", false);

  await sheet.getByRole("button", { name: "Correct them" }).click();
  await expect(sheet).toBeHidden();
  await expect(top).toHaveCount(0);
  await expect(figures).toContainText("Quantity100");
  await expect(page.getByRole("region", { name: "Splits" })).toContainText(
    "10 → 100 shares",
  );
  await capture(page, "adjusted-fixed");

  // The transaction itself now reads on the scale before the split.
  await page.goto(`/transactions/${bought.id}`);
  const details = page.getByRole("region", { name: "Details" });
  await expect(details).toContainText("Quantity10");
  await expect(details).toContainText("Unit price€1,200.00");
});

test("a reported unclear split asks what happened, and keeping the number leaves it unchanged", async ({
  page,
}) => {
  await startSplitsMarket(page, "2026-11-20 1253:1000\n");
  const instrumentId = await addEquity(page, "ASK1", "Asking Corp");
  const account = await addAccount(page, "Asking Broker", "Asking Account");
  await buy(page, account.id, instrumentId, "2026-11-05", "10", "100");
  await expect
    .poll(
      async () => {
        const res = await page.request.get(
          `/api/v1/screens/holding/${instrumentId}`,
        );
        if (res.status() !== 200) return "";
        return (await res.json()).splits?.[0]?.status ?? "";
      },
      { timeout: 15_000 },
    )
    .toBe("asking");

  const url = `/holdings/${instrumentId}?accountId=${account.id}`;
  const top = page.getByRole("region", { name: "Check split" });
  await page.goto(url);
  await expect(top).toContainText("What happened to your shares?");
  await expect(top).toContainText("1253:1000 split on 20 Nov 2026");
  await capture(page, "asking-top");

  await page.goto(`/holdings?accountId=${account.id}`);
  const row = page
    .getByRole("region", { name: "Holdings" })
    .getByRole("link", { name: /Asking Corp/ });
  await expect(row).toContainText("Check split");
  await capture(page, "asking-badge");

  await page.goto(url);
  await page
    .getByRole("region", { name: "Check split" })
    .getByRole("button")
    .click();
  const sheet = page.getByRole("dialog", {
    name: "What happened to your shares?",
  });
  await expect(sheet).toContainText(
    "A split of 1253:1000 was reported on 20 Nov 2026.",
  );
  await sheet.getByRole("radio", { name: "The number didn't change" }).check();
  await capture(page, "asking-sheet", false);
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect(sheet).toBeHidden();

  await expect(top).toHaveCount(0);
  const splits = page.getByRole("region", { name: "Splits" });
  await expect(splits).toContainText("1253:1000");
  await expect(splits).toContainText("Number of shares unchanged");
  await capture(page, "asking-unchanged");

  await page.goto(`/holdings?accountId=${account.id}`);
  await expect(
    page
      .getByRole("region", { name: "Holdings" })
      .getByRole("link", { name: /Asking Corp/ }),
  ).not.toContainText("Check split");
});

test("a reverse split's fraction offers a sale prefilled with its quantity and day", async ({
  page,
}) => {
  clearReportedSplits();
  const instrumentId = createInstrument("FRC1", "Fraction Corp");
  const account = await addAccount(page, "Fraction Broker", "Fraction Account");
  await buy(page, account.id, instrumentId, "2024-05-10", "100", "120");
  const added = await page.request.post(
    `/api/v1/instruments/${instrumentId}/splits`,
    { data: { date: "2024-06-10", newUnits: 1, oldUnits: 8 } },
  );
  expect(added.status()).toBe(201);

  const url = `/holdings/${instrumentId}?accountId=${account.id}`;
  const figures = page.getByRole("region", { name: "Value" });
  const top = page.getByRole("region", { name: "Check split" });
  await page.goto(url);
  await expect(top).toContainText("Were you paid cash for 0.5 share?");
  await capture(page, "fraction-top");

  await page
    .getByRole("region", { name: "Check split" })
    .getByRole("button")
    .click();
  let sheet = page.getByRole("dialog", { name: "Check split" });
  await expect(sheet).toContainText(
    "The 1:8 split on 10 Jun 2024 left 0.5 share in Fraction Account. Were you paid cash for it?",
  );
  await capture(page, "fraction-sheet", false);
  await sheet.getByRole("button", { name: "Record the sale" }).click();

  // The sale opens with the fraction's quantity and the split's day.
  sheet = page.getByRole("dialog", { name: "Add transaction" });
  await expect(sheet.getByRole("heading", { name: "Sell FRC1" })).toBeVisible();
  await expect(sheet.locator('input[name="quantity"]')).toHaveValue("0.5");
  await expect(sheet.locator('input[name="date"]')).toHaveValue("2024-06-10");
  await capture(page, "fraction-sale-sheet", false);
  await sheet.getByRole("radio", { name: "Per unit" }).check();
  await sheet.getByLabel("Unit price · EUR").fill("12");
  await sheet.getByRole("button", { name: "Add sale" }).click();
  await expect(sheet).toBeHidden();

  await expect(top).toHaveCount(0);
  await expect(figures).toContainText("Quantity12");
  await capture(page, "fraction-after-sale");
});
