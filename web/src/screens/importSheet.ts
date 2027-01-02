import { ApiError } from "../api";
import type {
  ImportColumns,
  ImportCounts,
  ImportMapping,
  ImportPreview,
} from "../api.gen";
import { formError } from "../formErrors";
import { t } from "../messages";

/** The sheet's pages, from choosing a file to the done page. */
export type ImportPage =
  "file" | "columns" | "types" | "instruments" | "preview" | "done";

/** The Grodt types a raw type value may map to. */
export const grodtTypes = [
  "buy",
  "sell",
  "deposit",
  "withdrawal",
  "exchange",
  "income",
  "ignore",
] as const;

const typeKeys: Record<string, string> = {
  buy: "import.type.buy",
  sell: "import.type.sell",
  deposit: "import.type.deposit",
  withdrawal: "import.type.withdrawal",
  exchange: "import.type.exchange",
  income: "import.type.income",
  ignore: "import.type.ignore",
} as const;

/** The server's key of a raw instrument value in a mapping: trimmed and upper-cased. */
export const instrumentKey = (value: string) => value.trim().toUpperCase();

/** The label of a Grodt type, as the Types page and the preview's rows name it. */
export const typeLabel = (type: string | null) =>
  type !== null && type in typeKeys
    ? t(typeKeys[type] as Parameters<typeof t>[0])
    : "";

/** Whether text is over the 1,000,000 bytes the preview accepts at once. */
export const isTooBig = (text: string) =>
  new TextEncoder().encode(text).length > 1_000_000;

/** The preview's counts line: each non-zero part, ready, duplicates, and skipped (problems plus ignored). */
export const countsLine = (counts: ImportCounts): string => {
  const parts: string[] = [];
  if (counts.ready > 0)
    parts.push(t("import.counts.ready", { count: String(counts.ready) }));
  if (counts.duplicates > 0)
    parts.push(
      t("import.counts.duplicates", { count: String(counts.duplicates) }),
    );
  const skipped = counts.problems + counts.ignored;
  if (skipped > 0)
    parts.push(t("import.counts.skipped", { count: String(skipped) }));
  return parts.join(" · ");
};

/** Why a preview row that is not ready is skipped, or undefined for a ready or paired row. */
export const rowReason = (status: string): string | undefined => {
  switch (status) {
    case "duplicate":
      return t("import.reason.duplicate");
    case "ignored":
      return t("import.reason.ignored");
    case "no-date":
      return t("import.reason.noDate");
    case "no-type":
      return t("import.reason.noType");
    case "no-number":
      return t("import.reason.noNumber");
    case "zero":
      return t("import.reason.zero");
    case "unknown-instrument":
      return t("import.reason.unknownInstrument");
    case "wrong-currency":
      return t("import.reason.wrongCurrency");
    case "unpaired-exchange":
      return t("import.reason.unpairedExchange");
    default:
      return undefined;
  }
};

/** The mapping after choosing a column for a field on the Columns page. */
export const setColumn = (
  mapping: ImportMapping,
  field: keyof ImportColumns,
  value: string,
): ImportMapping => ({
  ...mapping,
  columns: { ...mapping.columns, [field]: value },
});

/** The mapping after choosing the date order on the Columns page. */
export const setDateOrder = (
  mapping: ImportMapping,
  dateOrder: string,
): ImportMapping => ({ ...mapping, dateOrder });

/** The mapping after choosing a Grodt type for a raw value on the Types page; "" clears it. */
export const setType = (
  mapping: ImportMapping,
  value: string,
  type: string,
): ImportMapping => {
  const types = { ...(mapping.types ?? {}) };
  if (type === "") delete types[value];
  else types[value] = type;
  return { ...mapping, types };
};

/** The mapping after choosing an instrument for a raw value on the Instruments page. */
export const setInstrument = (
  mapping: ImportMapping,
  value: string,
  id: string,
): ImportMapping => ({
  ...mapping,
  instruments: {
    ...(mapping.instruments ?? {}),
    [instrumentKey(value)]: id,
  },
});

/** The mapping after skipping a raw instrument value's rows on the Instruments page. */
export const skipInstrument = (
  mapping: ImportMapping,
  value: string,
): ImportMapping => setInstrument(mapping, value, "ignore");

/** Whether the Dates select shows: a sample cell of the chosen Date column contains "/". */
export const showDateOrder = (
  columns: string[],
  sample: string[][],
  dateColumn: string,
): boolean => {
  if (!dateColumn) return false;
  const index = columns.indexOf(dateColumn);
  if (index < 0) return false;
  return sample.some((row) => (row[index] ?? "").includes("/"));
};

/** The first non-empty cell of a chosen column in sample, as the Columns page's field description. */
export const sampleHint = (
  columns: string[],
  sample: string[][],
  column: string,
): string | undefined => {
  if (!column) return undefined;
  const index = columns.indexOf(column);
  if (index < 0) return undefined;
  for (const row of sample) {
    const value = row[index] ?? "";
    if (value !== "") return value;
  }
  return undefined;
};

/** Whether a page's next action is enabled. */
export const nextEnabled = (
  page: ImportPage,
  mapping: ImportMapping,
  preview: ImportPreview | null,
): boolean => {
  if (page === "columns")
    return mapping.columns.date !== "" && mapping.columns.type !== "";
  if (page === "types")
    return (
      (preview?.typeValues.length ?? 0) > 0 &&
      (preview?.typeValues ?? []).every(
        (value) => (mapping.types?.[value] ?? "") !== "",
      )
    );
  if (page === "instruments")
    return (preview?.unknownInstruments ?? []).every(
      (unknown) =>
        (mapping.instruments?.[instrumentKey(unknown.value)] ?? "") !== "",
    );
  if (page === "preview") return (preview?.counts.ready ?? 0) > 0;
  return false;
};

/** The alert for an import refusal: a 422 "rows.<n>" field as "Line {n}: {message}", else the form's error line. */
export const importError = (error: Error | null): string | undefined => {
  if (!error) return undefined;
  if (error instanceof ApiError && error.status === 422) {
    const fields = error.fields ?? {};
    const key = Object.keys(fields).find((name) => /^rows\.\d+$/.test(name));
    if (key) {
      return t("import.lineError", {
        line: key.slice("rows.".length),
        message: fields[key],
      });
    }
  }
  return formError(error);
};

/** The message a file's preview refusal shows under the file button, or the form's error line. */
export const fileError = (error: Error | null): string | undefined => {
  if (!error) return undefined;
  if (error instanceof ApiError && error.fields?.file) return error.fields.file;
  return formError(error);
};
