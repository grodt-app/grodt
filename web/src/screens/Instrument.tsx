import {
  Button,
  decimalPattern,
  decimalText,
  Form,
  FormAlert,
  Sheet,
  Submit,
  Text,
  TextField,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import type { Instrument, InstrumentUpdate } from "../api.gen";
import { formErrors } from "../formErrors";
import { t } from "../messages";
import { readDecimal, sameDecimal } from "../money";
import { meQuery, refetchInstruments } from "../queries";

/**
 * The sheet of an instrument: the user's own name and stock share for it, which only they see, and a
 * button to clear each back to the instrument's own. Saving closes it; a clear keeps it open with the new values.
 */
export function InstrumentSheet({
  instrument,
  open,
  onClose,
}: {
  instrument: Instrument;
  open: boolean;
  onClose: () => void;
}) {
  return (
    <Sheet title={t("instrument.title")} open={open} onClose={onClose}>
      {/* Keyed by the values, so that the form starts afresh with them after a clear. */}
      <InstrumentForm
        key={`${instrument.name} ${instrument.stockShare}`}
        instrument={instrument}
        onSaved={onClose}
      />
    </Sheet>
  );
}

function InstrumentForm({
  instrument: i,
  onSaved,
}: {
  instrument: Instrument;
  onSaved: () => void;
}) {
  const queryClient = useQueryClient();
  const patch = useMutation({
    mutationFn: ({ body }: { body: InstrumentUpdate; close: boolean }) =>
      api<Instrument>("PATCH", `/api/v1/instruments/${i.id}`, body),
    onSuccess: async (_, { close }) => {
      await refetchInstruments(queryClient);
      if (close) onSaved();
    },
  });
  const err = patch.error;
  const locale = useQuery(meQuery).data?.locale ?? "en-GB";
  const errors = formErrors(err, {
    name: "instrument.name.invalid",
    stockShare: {
      key: "instrument.stockShare.invalid",
      params: { example: decimalText("0.6", locale) },
    },
  });
  return (
    <Form
      error={err}
      focusFirst
      onSubmit={(f) => {
        const name = String(f.get("name")).trim();
        const raw = String(f.get("stockShare") ?? "");
        const stockShare = readDecimal(raw, locale) ?? raw.trim();
        // Only what changed, so that an untouched field does not become the user's own.
        const body: InstrumentUpdate = {};
        if (name !== i.name) body.name = name;
        if (!sameDecimal(stockShare, i.stockShare))
          body.stockShare = stockShare;
        patch.mutate({ body, close: true });
      }}
    >
      <Text variant="label" tone="muted">
        {i.symbol}
        {i.exchange && ` · ${i.exchange}`} · {i.currency}
      </Text>
      <TextField
        name="name"
        label={t("field.name")}
        hint={t("instrument.name.hint")}
        defaultValue={i.name}
        autoComplete="off"
        required
        maxLength={200}
        error={errors.field("name")}
      />
      {i.override.name !== null && (
        <Button
          variant="secondary"
          disabled={patch.isPending}
          onPress={() => patch.mutate({ body: { name: null }, close: false })}
        >
          {t("instrument.name.clear")}
        </Button>
      )}
      <TextField
        name="stockShare"
        label={t("field.stockShare")}
        hint={t("instrument.stockShare.hint")}
        defaultValue={decimalText(i.stockShare, locale)}
        inputMode="decimal"
        autoComplete="off"
        required
        pattern={decimalPattern(locale, 4)}
        onInvalid={(e) =>
          e.currentTarget.setCustomValidity(
            t("instrument.stockShare.invalid", {
              example: decimalText("0.6", locale),
            }),
          )
        }
        onInput={(e) => e.currentTarget.setCustomValidity("")}
        error={errors.field("stockShare")}
      />
      {i.override.stockShare !== null && (
        <Button
          variant="secondary"
          disabled={patch.isPending}
          onPress={() =>
            patch.mutate({ body: { stockShare: null }, close: false })
          }
        >
          {t("instrument.stockShare.clear")}
        </Button>
      )}
      <FormAlert message={errors.alert} />
      <Submit pending={patch.isPending} needsChange>
        {t("form.save")}
      </Submit>
    </Form>
  );
}
