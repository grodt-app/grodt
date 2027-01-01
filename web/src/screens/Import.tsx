import {
  Button,
  FileButton,
  FormAlert,
  Group,
  GroupRow,
  Heading,
  List,
  type ListItem,
  SelectField,
  Sheet,
  SheetPage,
  Stack,
  Text,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api, newKey } from "../api";
import type {
  ImportAnswer,
  ImportColumns,
  ImportMapping,
  ImportPreview,
  ImportRequest,
  ImportRow,
  Instrument,
} from "../api.gen";
import { type MessageKey, t } from "../messages";
import { instrumentsQuery, meQuery, refetchLedger } from "../queries";
import { PickerBody } from "./InstrumentPicker";
import {
  countsLine,
  fileError,
  grodtTypes,
  type ImportPage,
  importError,
  instrumentKey,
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
  typeLabel,
} from "./importSheet";

const fields: (keyof ImportColumns)[] = [
  "date",
  "type",
  "instrument",
  "quantity",
  "price",
  "amount",
  "fee",
  "currency",
];

const fieldLabels: Record<keyof ImportColumns, MessageKey> = {
  date: "import.field.date",
  type: "import.field.type",
  instrument: "import.field.instrument",
  quantity: "import.field.quantity",
  price: "import.field.price",
  amount: "import.field.amount",
  fee: "import.field.fee",
  currency: "import.field.currency",
};

export function ImportSheet({
  accountId,
  open,
  onClose,
}: {
  accountId: string;
  open: boolean;
  onClose: () => void;
}) {
  const instruments = useQuery({ ...instrumentsQuery, enabled: open }).data
    ?.items;
  const me = useQuery({ ...meQuery, enabled: open }).data;
  if (!instruments || !me) return null;
  return (
    <ImportSheetBody
      accountId={accountId}
      open={open}
      onClose={onClose}
      instruments={instruments}
      locale={me.locale}
    />
  );
}

function ImportSheetBody({
  accountId,
  open,
  onClose,
  instruments,
  locale,
}: {
  accountId: string;
  open: boolean;
  onClose: () => void;
  instruments: Instrument[];
  locale: string;
}) {
  const queryClient = useQueryClient();
  const [key] = useState(newKey);
  const [page, setPage] = useState<ImportPage>("file");
  const [text, setText] = useState("");
  const [mapping, setMapping] = useState<ImportMapping | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [answer, setAnswer] = useState<ImportAnswer | null>(null);
  const [picking, setPicking] = useState<string | null>(null);
  const [tooBig, setTooBig] = useState(false);

  const filePreview = useMutation({
    mutationFn: (file: string) => {
      const body: ImportRequest = {
        accountId,
        portfolioId: null,
        file,
        mapping: null,
      };
      return api<ImportPreview>("POST", "/api/v1/imports/preview", body);
    },
    onSuccess: (data) => {
      setPreview(data);
      setMapping(data.mapping);
      setPage(data.saved ? "preview" : "columns");
    },
  });
  const rePreview = useMutation({
    mutationFn: (next: ImportMapping) => {
      const body: ImportRequest = {
        accountId,
        portfolioId: null,
        file: text,
        mapping: next,
      };
      return api<ImportPreview>("POST", "/api/v1/imports/preview", body);
    },
  });
  const submitImport = useMutation({
    mutationFn: (next: ImportMapping) => {
      const body: ImportRequest = {
        accountId,
        portfolioId: null,
        file: text,
        mapping: next,
      };
      return api<ImportAnswer>("POST", "/api/v1/imports", body, {
        "Idempotency-Key": key,
      });
    },
    onSuccess: (data) => {
      setAnswer(data);
      setPage("done");
    },
  });

  const chooseFile = (_name: string, contents: string) => {
    setText(contents);
    setPreview(null);
    setMapping(null);
    setAnswer(null);
    setPicking(null);
    setTooBig(false);
    filePreview.reset();
    rePreview.reset();
    submitImport.reset();
    if (isTooBig(contents)) {
      setTooBig(true);
      return;
    }
    filePreview.mutate(contents);
  };

  const runPreview = async (
    next: ImportMapping,
    after: (data: ImportPreview) => void,
  ) => {
    rePreview.reset();
    try {
      const data = await rePreview.mutateAsync(next);
      setPreview(data);
      setMapping(data.mapping);
      after(data);
    } catch {
      // The refusal shows on the page as its alert.
    }
  };

  const mappingError = (data: ImportPreview) =>
    Object.keys(data.mappingErrors ?? {}).length > 0;

  const nextFromColumns = () => {
    if (!mapping) return;
    void runPreview(mapping, (data) => {
      if (mappingError(data)) return;
      setPage("types");
    });
  };

  const nextFromTypes = () => {
    if (!mapping) return;
    void runPreview(mapping, (data) => {
      if (mappingError(data)) {
        const errors = Object.keys(data.mappingErrors ?? {});
        if (
          errors.some(
            (name) =>
              name.startsWith("mapping.columns") ||
              name === "mapping.dateOrder",
          )
        )
          setPage("columns");
        return;
      }
      setPage(data.unknownInstruments.length > 0 ? "instruments" : "preview");
    });
  };

  const nextFromInstruments = () => {
    if (!mapping) return;
    void runPreview(mapping, (data) => {
      if (mappingError(data)) {
        setPage("columns");
        return;
      }
      setPage("preview");
    });
  };

  const importNow = () => {
    if (!mapping) return;
    submitImport.mutate(mapping);
  };

  const finish = async () => {
    await refetchLedger(queryClient);
    onClose();
  };

  let back: (() => void) | undefined;
  if (picking !== null) back = () => setPicking(null);
  else if (page === "columns") back = () => setPage("file");
  else if (page === "types") back = () => setPage("columns");
  else if (page === "instruments") back = () => setPage("types");
  else if (page === "preview")
    back = () =>
      setPage(
        (preview?.unknownInstruments.length ?? 0) > 0 ? "instruments" : "types",
      );

  let content: ReactNode;
  if (page === "file") {
    content = (
      <SheetPage key="file">
        <Stack gap="md">
          <Heading level={3}>{t("import.page.file")}</Heading>
          <Text tone="muted">{t("import.intro")}</Text>
          <FileButton
            label={t("import.choose")}
            accept=".csv,.txt,text/csv,text/plain"
            onFile={chooseFile}
          />
          <FormAlert
            message={tooBig ? t("import.tooBig") : fileError(filePreview.error)}
          />
        </Stack>
      </SheetPage>
    );
  } else if (page === "columns" && preview && mapping) {
    content = (
      <SheetPage key="columns">
        <Stack gap="md">
          <Heading level={3}>{t("import.page.columns")}</Heading>
          {fields.map((field) => (
            <SelectField
              key={field}
              name={`import-${field}`}
              label={t(fieldLabels[field])}
              options={[
                ["", t("import.column.none")],
                ...preview.columns.map((column): [string, string] => [
                  column,
                  column,
                ]),
              ]}
              value={mapping.columns[field]}
              onChange={(value) =>
                setMapping((current) =>
                  current ? setColumn(current, field, value) : current,
                )
              }
              hint={sampleHint(
                preview.columns,
                preview.sample,
                mapping.columns[field],
              )}
              error={preview.mappingErrors?.[`mapping.columns.${field}`]}
            />
          ))}
          {showDateOrder(
            preview.columns,
            preview.sample,
            mapping.columns.date,
          ) && (
            <SelectField
              name="import-dateOrder"
              label={t("import.dateOrder")}
              options={[
                ["dmy", t("import.dateOrder.dmy")],
                ["mdy", t("import.dateOrder.mdy")],
              ]}
              value={mapping.dateOrder}
              onChange={(value) =>
                setMapping((current) =>
                  current ? setDateOrder(current, value) : current,
                )
              }
              error={preview.mappingErrors?.["mapping.dateOrder"]}
            />
          )}
          <FormAlert message={importError(rePreview.error)} />
          <Button
            variant="primary"
            wide
            disabled={!nextEnabled("columns", mapping, preview)}
            pending={rePreview.isPending}
            onPress={nextFromColumns}
          >
            {t("import.next")}
          </Button>
        </Stack>
      </SheetPage>
    );
  } else if (page === "types" && preview && mapping) {
    content = (
      <SheetPage key="types">
        <Stack gap="md">
          <Heading level={3}>{t("import.page.types")}</Heading>
          {preview.typeValues.map((value) => (
            <SelectField
              key={value}
              name={`import-type-${value}`}
              label={value}
              options={[
                ["", t("import.type.choose")],
                ...grodtTypes.map((type): [string, string] => [
                  type,
                  typeLabel(type),
                ]),
              ]}
              value={mapping.types?.[value] ?? ""}
              onChange={(next) =>
                setMapping((current) =>
                  current ? setType(current, value, next) : current,
                )
              }
            />
          ))}
          <FormAlert
            message={
              preview.mappingErrors?.["mapping.types"] ??
              importError(rePreview.error)
            }
          />
          <Button
            variant="primary"
            wide
            disabled={!nextEnabled("types", mapping, preview)}
            pending={rePreview.isPending}
            onPress={nextFromTypes}
          >
            {t("import.next")}
          </Button>
        </Stack>
      </SheetPage>
    );
  } else if (page === "instruments" && preview && mapping) {
    if (picking !== null) {
      const key = instrumentKey(picking);
      const chosenId = mapping.instruments?.[key];
      const count =
        preview.unknownInstruments.find((unknown) => unknown.value === picking)
          ?.count ?? 0;
      content = (
        <SheetPage key={`pick:${picking}`}>
          <Stack gap="md">
            <PickerBody
              instruments={instruments}
              value={chosenId === "ignore" ? "" : (chosenId ?? "")}
              onChoose={(id) => {
                setMapping((current) =>
                  current ? setInstrument(current, picking, id) : current,
                );
                setPicking(null);
              }}
              market
              locale={locale}
              edit={false}
            />
            <Button
              variant="secondary"
              wide
              onPress={() => {
                setMapping((current) =>
                  current ? skipInstrument(current, picking) : current,
                );
                setPicking(null);
              }}
            >
              {t("import.instrument.skip", {
                count: String(count),
              })}
            </Button>
          </Stack>
        </SheetPage>
      );
    } else {
      content = (
        <SheetPage key="instruments">
          <Stack gap="md">
            <Heading level={3}>{t("import.page.instruments")}</Heading>
            <Group>
              {preview.unknownInstruments.map(({ value, count }) => {
                const id = mapping.instruments?.[instrumentKey(value)];
                const symbol =
                  id && id !== "ignore"
                    ? instruments.find((instrument) => instrument.id === id)
                        ?.symbol
                    : undefined;
                const hint =
                  id === "ignore"
                    ? t("import.instrument.skipped")
                    : (symbol ??
                      t("import.instrument.rows", {
                        count: String(count),
                      }));
                return (
                  <GroupRow
                    key={value}
                    label={value}
                    hint={hint}
                    onPress={() => setPicking(value)}
                  />
                );
              })}
            </Group>
            <FormAlert message={importError(rePreview.error)} />
            <Button
              variant="primary"
              wide
              disabled={!nextEnabled("instruments", mapping, preview)}
              pending={rePreview.isPending}
              onPress={nextFromInstruments}
            >
              {t("import.next")}
            </Button>
          </Stack>
        </SheetPage>
      );
    }
  } else if (page === "preview" && preview && mapping) {
    const listed = preview.rows.filter((row) => row.status !== "paired");
    const shown = listed.slice(0, 200);
    const more = listed.length - shown.length;
    const item = (row: ImportRow): ListItem => {
      const title = [row.date, typeLabel(row.type)]
        .filter((part): part is string => !!part)
        .join(" · ");
      let detail: string | undefined;
      if (row.status === "ready") {
        const parts = [row.instrument, row.quantity].filter(
          (part): part is string => !!part,
        );
        detail = parts.length > 0 ? parts.join(" · ") : undefined;
      } else {
        detail = rowReason(row.status);
      }
      return {
        id: String(row.line),
        title,
        detail,
        value: row.amount ?? undefined,
      };
    };
    content = (
      <SheetPage key="preview">
        <Stack gap="md">
          <Heading level={3}>{t("import.page.preview")}</Heading>
          <Text tone="muted">{countsLine(preview.counts)}</Text>
          <Text tone="muted">
            {preview.settlement === "cash"
              ? t("import.settlement.cash")
              : t("import.settlement.external")}
          </Text>
          <List
            items={shown.map(item)}
            tail={
              more > 0
                ? [
                    {
                      id: "more",
                      title: t("import.more", { count: String(more) }),
                      muted: true,
                    },
                  ]
                : undefined
            }
          />
          <Button variant="text" onPress={() => setPage("columns")}>
            {t("import.columnsBack")}
          </Button>
          <FormAlert message={importError(submitImport.error)} />
          <Button
            variant="primary"
            wide
            disabled={!nextEnabled("preview", mapping, preview)}
            pending={submitImport.isPending}
            onPress={importNow}
          >
            {t("import.importButton", {
              count: String(preview.counts.ready),
            })}
          </Button>
        </Stack>
      </SheetPage>
    );
  } else if (page === "done" && answer) {
    const skipped = answer.skipped + answer.ignored;
    content = (
      <SheetPage key="done">
        <Stack gap="md">
          <Heading level={3}>{t("import.page.done")}</Heading>
          <Text>
            {t("import.done.imported", {
              count: String(answer.imported),
            })}
          </Text>
          {answer.duplicates !== 0 && (
            <Text>
              {t("import.done.duplicates", {
                count: String(answer.duplicates),
              })}
            </Text>
          )}
          {skipped !== 0 && (
            <Text>{t("import.done.skipped", { count: String(skipped) })}</Text>
          )}
          <Button
            variant="primary"
            wide
            onPress={() => {
              void finish();
            }}
          >
            {t("import.doneButton")}
          </Button>
        </Stack>
      </SheetPage>
    );
  } else {
    content = (
      <SheetPage key="loading">
        <Text tone="muted">{t("import.loading")}</Text>
      </SheetPage>
    );
  }

  return (
    <Sheet
      title={t("import.title")}
      open={open}
      onClose={onClose}
      onBack={back}
    >
      {content}
    </Sheet>
  );
}
