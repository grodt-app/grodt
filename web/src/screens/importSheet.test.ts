import { describe, expect, test } from "vitest";
import { ApiError } from "../api";
import type { ImportColumns, ImportMapping, ImportPreview } from "../api.gen";
import {
  countsLine,
  fileError,
  grodtTypes,
  importError,
  isTooBig,
  nextEnabled,
  rowReason,
  sampleHint,
  setColumn,
  setDateOrder,
  setInstrument,
  setType,
  showDateOrder,
  skipInstrument,
} from "./importSheet";

const columns: ImportColumns = {
  date: "Date",
  type: "Type",
  instrument: "Instrument",
  quantity: "Quantity",
  price: "Price",
  amount: "Amount",
  fee: "Fee",
  currency: "Currency",
};

const mapping = (): ImportMapping => ({
  columns: { ...columns },
  types: { Buy: "buy" },
  instruments: {},
  dateOrder: "dmy",
});

const preview = (overrides: Partial<ImportPreview> = {}): ImportPreview => ({
  columns: ["Date", "Type"],
  sample: [],
  mapping: mapping(),
  mappingErrors: {},
  typeValues: ["Buy"],
  unknownInstruments: [],
  settlement: "cash",
  rows: [],
  counts: { ready: 1, duplicates: 0, ignored: 0, problems: 0 },
  saved: false,
  ...overrides,
});

describe("countsLine", () => {
  test("lists each non-zero part", () => {
    expect(
      countsLine({ ready: 3, duplicates: 0, ignored: 0, problems: 0 }),
    ).toBe("3 to import");
    expect(
      countsLine({ ready: 0, duplicates: 2, ignored: 0, problems: 0 }),
    ).toBe("2 already in Grodt");
    expect(
      countsLine({ ready: 0, duplicates: 0, ignored: 1, problems: 1 }),
    ).toBe("2 skipped");
  });

  test("joins parts with a middle dot and leaves zero parts out", () => {
    expect(
      countsLine({ ready: 3, duplicates: 1, ignored: 1, problems: 1 }),
    ).toBe("3 to import · 1 already in Grodt · 2 skipped");
    expect(
      countsLine({ ready: 0, duplicates: 0, ignored: 0, problems: 0 }),
    ).toBe("");
  });
});

test("rowReason names every skip status and none for ready or paired", () => {
  expect(rowReason("ready")).toBeUndefined();
  expect(rowReason("paired")).toBeUndefined();
  expect(rowReason("duplicate")).toBe("Already in Grodt");
  expect(rowReason("ignored")).toBe("Ignored");
  expect(rowReason("no-date")).toBe("No date");
  expect(rowReason("no-type")).toBe("Choose a type");
  expect(rowReason("no-number")).toBe("A number is missing");
  expect(rowReason("zero")).toBe("Quantity or amount is 0");
  expect(rowReason("unknown-instrument")).toBe("Instrument not found");
  expect(rowReason("wrong-currency")).toBe("Not in the instrument's currency");
  expect(rowReason("unpaired-exchange")).toBe(
    "An exchange without its other half",
  );
});

describe("mapping choices", () => {
  test("setColumn replaces one column of a new mapping", () => {
    const m = mapping();
    const next = setColumn(m, "date", "Trade Date");
    expect(next.columns.date).toBe("Trade Date");
    expect(next.columns.type).toBe("Type");
    expect(m.columns.date).toBe("Date");
  });

  test("setDateOrder sets the date order", () => {
    const m = mapping();
    expect(setDateOrder(m, "mdy").dateOrder).toBe("mdy");
    expect(m.dateOrder).toBe("dmy");
  });

  test("setType adds a type on a new map", () => {
    const m: ImportMapping = { ...mapping(), types: null };
    expect(setType(m, "Buy", "buy").types).toEqual({ Buy: "buy" });
    expect(m.types).toBeNull();
  });

  test("setType with an empty type removes the key and disables Next", () => {
    const m = mapping();
    const cleared = setType(m, "Buy", "");
    expect(cleared.types).toEqual({});
    expect(m.types).toEqual({ Buy: "buy" });
    expect(nextEnabled("types", cleared, preview())).toBe(false);
  });

  test("setInstrument stores the upper-cased key on a new map", () => {
    const m: ImportMapping = { ...mapping(), instruments: null };
    expect(setInstrument(m, " vwce ", "id-1").instruments).toEqual({
      VWCE: "id-1",
    });
    expect(m.instruments).toBeNull();
  });

  test("skipInstrument maps the upper-cased value to ignore", () => {
    const m = mapping();
    const next = skipInstrument(m, " nope ");
    expect(next.instruments).toEqual({ NOPE: "ignore" });
    expect(m.instruments).toEqual({});
  });
});

test("the Grodt types are the seven the API accepts", () => {
  expect(grodtTypes).toEqual([
    "buy",
    "sell",
    "deposit",
    "withdrawal",
    "exchange",
    "income",
    "ignore",
  ]);
});

describe("nextEnabled", () => {
  test("Columns waits for a Date and a Type column", () => {
    const m = mapping();
    expect(nextEnabled("columns", m, preview())).toBe(true);
    expect(nextEnabled("columns", setColumn(m, "date", ""), preview())).toBe(
      false,
    );
    expect(nextEnabled("columns", setColumn(m, "type", ""), preview())).toBe(
      false,
    );
  });

  test("Types waits for every type value to have a type", () => {
    const p = preview({ typeValues: ["Buy", "Sell"] });
    expect(nextEnabled("types", mapping(), p)).toBe(false);
    expect(nextEnabled("types", setType(mapping(), "Sell", "sell"), p)).toBe(
      true,
    );
  });

  test("Instruments waits for every unknown value to be picked or skipped, Preview only with ready rows", () => {
    expect(nextEnabled("instruments", mapping(), preview())).toBe(true);
    const unknown = preview({
      unknownInstruments: [{ value: "nope", count: 2 }],
    });
    expect(nextEnabled("instruments", mapping(), unknown)).toBe(false);
    expect(
      nextEnabled(
        "instruments",
        setInstrument(mapping(), "nope", "id"),
        unknown,
      ),
    ).toBe(true);
    expect(
      nextEnabled("instruments", skipInstrument(mapping(), "nope"), unknown),
    ).toBe(true);
    expect(
      nextEnabled(
        "preview",
        mapping(),
        preview({
          counts: { ready: 0, duplicates: 2, ignored: 0, problems: 0 },
        }),
      ),
    ).toBe(false);
    expect(nextEnabled("preview", mapping(), preview())).toBe(true);
  });

  test("File and Done have no next action", () => {
    expect(nextEnabled("file", mapping(), preview())).toBe(false);
    expect(nextEnabled("done", mapping(), preview())).toBe(false);
  });
});

describe("showDateOrder", () => {
  test("shows when a sample cell of the chosen Date column has a slash", () => {
    expect(
      showDateOrder(
        ["Date", "Type"],
        [
          ["2025-01-02", "Buy"],
          ["02/01/2025", "Sell"],
        ],
        "Date",
      ),
    ).toBe(true);
    expect(
      showDateOrder(["Date", "Type"], [["2025-01-02", "Buy"]], "Date"),
    ).toBe(false);
    expect(
      showDateOrder(["Date", "Note"], [["2025-01-02", "1/2"]], "Note"),
    ).toBe(true);
    expect(showDateOrder(["Date"], [["02/01/2025"]], "")).toBe(false);
  });
});

test("sampleHint gives the first non-empty cell of the chosen column, or none", () => {
  expect(sampleHint(["Date", "Type"], [["2025-01-02", "Buy"]], "Type")).toBe(
    "Buy",
  );
  expect(
    sampleHint(
      ["Date", "Type"],
      [
        ["", "Buy"],
        ["2025-01-02", ""],
      ],
      "Date",
    ),
  ).toBe("2025-01-02");
  expect(
    sampleHint(
      ["Date", "Type"],
      [
        ["", ""],
        ["", ""],
      ],
      "Date",
    ),
  ).toBeUndefined();
  expect(sampleHint(["Date"], [[""]], "Date")).toBeUndefined();
  expect(sampleHint(["Date"], [["2025-01-02"]], "")).toBeUndefined();
});

test("isTooBig counts UTF-8 bytes, not string length", () => {
  expect(isTooBig("a".repeat(1_000_000))).toBe(false);
  expect(isTooBig("a".repeat(1_000_001))).toBe(true);
  const wide = "é".repeat(500_001);
  expect(wide.length).toBeLessThan(1_000_000);
  expect(isTooBig(wide)).toBe(true);
});

describe("importError", () => {
  test("a 422 on rows.<n> becomes Line {n}: {message}", () => {
    const error = new ApiError(422, {
      code: "validation_failed",
      message: "Not enough cash in Main.",
      fields: { "rows.3": "Not enough cash in Main." },
    });
    expect(importError(error)).toBe("Line 3: Not enough cash in Main.");
    expect(
      importError(
        new ApiError(422, {
          code: "validation_failed",
          message: "Bad row",
          fields: { "rows.12": "Bad row" },
        }),
      ),
    ).toBe("Line 12: Bad row");
  });

  test("other errors get the form's error line, and no error gets none", () => {
    expect(importError(null)).toBeUndefined();
    expect(importError(new Error("offline"))).toBe(
      "That did not work just now. Try again.",
    );
  });
});

test("fileError shows the server's file message", () => {
  expect(
    fileError(
      new ApiError(422, {
        code: "validation_failed",
        message: "Bad file",
        fields: { file: "This file has no columns Grodt can read." },
      }),
    ),
  ).toBe("This file has no columns Grodt can read.");
  expect(fileError(null)).toBeUndefined();
});
