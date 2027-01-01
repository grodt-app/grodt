import * as PiggyBank from "@grodt/piggybank";
import {
  AmountField,
  Badge,
  Button,
  Card,
  ConfirmSheet,
  type Crumb,
  DateField,
  type DirectionLabels,
  decimalText,
  Form,
  Group,
  GroupRow,
  type GroupRowProps,
  Inline,
  PageHeader,
  type PropSpec,
  RadioList,
  Section,
  SegmentedControl,
  SelectField,
  Sheet,
  Skeleton,
  Stack,
  Submit,
  Switch,
  Text,
  TextField,
} from "@grodt/piggybank";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Component,
  type ComponentType,
  type ReactNode,
  useEffect,
  useReducer,
  useState,
} from "react";
import { ApiError, api, newKey } from "./api";
import type {
  Account,
  ActionResult,
  Brokerage,
  PluginNode,
  PluginView,
  Portfolio,
  Target,
} from "./api.gen";
import { t } from "./messages";
import { readDecimal, todayIn } from "./money";
import { accountOptions, portfolioOptions } from "./placeOptions";
import {
  flow,
  type Shown,
  startFlow,
  trailOf,
  type Values,
} from "./pluginFlow";
import {
  fieldsOf,
  firstIs,
  isLive,
  type TreeField,
  viewTitle,
  wordsText,
} from "./pluginTree";
import {
  accountsQuery,
  brokeragesQuery,
  meQuery,
  portfoliosQuery,
  refetchLedger,
} from "./queries";

/** What a screen reader hears of each direction, after the value. */
const directionLabels: DirectionLabels = {
  up: t("figure.up"),
  down: t("figure.down"),
  flat: t("figure.flat"),
};

/**
 * What the user types fields in and chooses from: their number and date format and today; their accounts, with their
 * brokerages, and their portfolios, for account and portfolio fields; and the account and portfolio the flow was
 * opened from, which those fields start on.
 */
type Typing = {
  locale: string;
  today: string;
  accounts: Account[];
  brokerages: Brokerage[];
  portfolios: Portfolio[];
  opened: Record<string, string>;
};

/** The first of ids that is the id of one of own, if any. */
const firstOwn = (
  own: { id: string }[],
  ...ids: (string | null | undefined)[]
) => ids.find((id) => id && own.some((o) => o.id === id));

/**
 * The text a field starts with: its default, a decimal in the user's format; a date field without one, empty; a
 * select on its default, else its first option; a bool "true"/"false". An account field starts on its default when
 * that is one of the user's accounts, else on the flow's, else on their first; a portfolio field likewise, else on
 * none: another user's id is never chosen.
 */
function startText(field: TreeField, typing: Typing): string {
  switch (field.kind) {
    case "decimal":
      return field.defaultValue === null
        ? ""
        : decimalText(field.defaultValue, typing.locale);
    case "select":
      return field.defaultValue ?? field.options[0]?.[0] ?? "";
    case "account":
      return (
        firstOwn(
          typing.accounts,
          field.defaultValue,
          typing.opened.accountId,
        ) ??
        typing.accounts[0]?.id ??
        ""
      );
    case "portfolio":
      return (
        firstOwn(
          typing.portfolios,
          field.defaultValue,
          typing.opened.portfolioId,
        ) ?? ""
      );
    case "bool":
      return field.defaultValue ?? "false";
    default:
      return field.defaultValue ?? "";
  }
}

/**
 * The values the plugin receives for fields as typed: exact, a decimal as a decimal string read in the user's format
 * and a date as YYYY-MM-DD; a bool as "true"/"false". A field left empty, or whose text is not a value of its type,
 * is left out.
 */
function exactValues(
  fields: TreeField[],
  typed: Values,
  typing: Typing,
): Values {
  const out: Values = {};
  for (const field of fields) {
    const raw = typed[field.name] ?? startText(field, typing);
    const value =
      field.kind === "decimal"
        ? readDecimal(raw, typing.locale)
        : field.kind === "date"
          ? /^\d{4}-\d{2}-\d{2}$/.test(raw)
            ? raw
            : null
          : raw;
    if (value) out[field.name] = value;
  }
  return out;
}

/** What a form needs from its frame: the fields as typed, their errors, and typing into one. */
type FormState = {
  typing: Typing;
  typed: Values;
  type: (name: string, text: string) => void;
  errors: Values;
  busy: boolean;
};

/** What a node needs from its frame: its form, whether an action is running, running and submitting targets, and going back. */
type Ctx = {
  form: FormState;
  busy: boolean;
  chrome: "frame" | "page" | "sheet";
  run: (target: Target) => void;
  submit: (target: Target) => void;
  canGoBack: boolean;
  goBack: () => void;
  trail: Crumb[];
};

/** One field of a plugin's form, drawn with PiggyBank's own fields; its value is typed in the user's format. */
function FieldView({ field, state }: { field: TreeField; state: FormState }) {
  const value = state.typed[field.name] ?? startText(field, state.typing);
  const common = {
    name: `plugin-${field.name}`,
    label: field.label,
    required: field.required,
    error: state.errors[field.name],
    value,
    hint: field.hint || undefined,
  };
  const { accounts, brokerages, portfolios } = state.typing;
  switch (field.kind) {
    case "account":
      // As the core's own forms offer them: each named with its brokerage.
      return (
        <SelectField
          {...common}
          onChange={(accountId) => state.type(field.name, accountId)}
          options={accountOptions(accounts, brokerages)}
        />
      );
    case "portfolio":
      // Not shown while the user has no portfolio, as in the core's own forms: none is sent.
      return portfolios.length === 0 ? null : (
        <SelectField
          {...common}
          onChange={(portfolioId) => state.type(field.name, portfolioId)}
          options={portfolioOptions(portfolios)}
        />
      );
    case "select":
      return (
        <SelectField
          {...common}
          onChange={(choice) => state.type(field.name, choice)}
          options={field.options}
        />
      );
    case "date":
      return (
        <Group>
          <PluginDate field={field} state={state} />
        </Group>
      );
    default:
      return (
        <TextField
          {...common}
          inputMode={field.kind === "decimal" ? "decimal" : undefined}
          maxLength={field.kind === "text" ? 500 : undefined}
          autoComplete="off"
          onChange={(text) => state.type(field.name, text)}
        />
      );
  }
}

/** Turns a field directly inside a Group into that GroupRow's props: select, input or toggle by its kind. */
function groupRowProps(
  field: TreeField,
  state: FormState,
): GroupRowProps | null {
  const value = state.typed[field.name] ?? startText(field, state.typing);
  const common = {
    label: field.label,
    hint: field.hint || undefined,
    error: state.errors[field.name],
  };
  const name = `plugin-${field.name}`;
  const onChange = (text: string) => state.type(field.name, text);
  const { accounts, brokerages, portfolios } = state.typing;
  switch (field.kind) {
    case "account":
      return {
        ...common,
        select: {
          name,
          value,
          options: accountOptions(accounts, brokerages),
          onChange,
          required: field.required,
        },
      };
    case "portfolio":
      // Not shown while the user has no portfolio, as in the core's own forms: none is sent.
      return portfolios.length === 0
        ? null
        : {
            ...common,
            select: {
              name,
              value,
              options: portfolioOptions(portfolios),
              onChange,
              required: field.required,
            },
          };
    case "select":
      return {
        ...common,
        select: {
          name,
          value,
          options: field.options,
          onChange,
          required: field.required,
        },
      };
    case "decimal":
      return {
        ...common,
        input: {
          name,
          value,
          onChange,
          required: field.required,
          inputMode: "decimal",
          placeholder: "0",
        },
      };
    case "text":
      return {
        ...common,
        input: {
          name,
          value,
          onChange,
          required: field.required,
          maxLength: 500,
        },
      };
    case "bool":
      return {
        ...common,
        toggle: {
          name,
          checked: value === "true",
          onChange: (checked) =>
            state.type(field.name, checked ? "true" : "false"),
        },
      };
    case "date":
      return null;
  }
}

/** A plugin's date field: PiggyBank's DateField row, with its calendar and its empty label. */
function PluginDate({ field, state }: { field: TreeField; state: FormState }) {
  const started = startText(field, state.typing);
  const value = state.typed[field.name] ?? started;
  return (
    <DateField
      name={`plugin-${field.name}`}
      label={field.label}
      defaultValue={started}
      value={value}
      today={state.typing.today}
      max={field.max ?? undefined}
      locale={state.typing.locale}
      error={state.errors[field.name]}
      required={field.required}
      emptyLabel={t("date.choose")}
      previousMonthLabel={t("date.previousMonth")}
      nextMonthLabel={t("date.nextMonth")}
      todayLabel={t("date.today")}
      yesterdayLabel={t("date.yesterday")}
      onChange={(day) => state.type(field.name, day)}
    />
  );
}

/** A field directly inside a Group: a date is PiggyBank's DateField row, and every other field is a GroupRow. */
function GroupField({ field, state }: { field: TreeField; state: FormState }) {
  if (field.kind === "date") return <PluginDate field={field} state={state} />;
  const row = groupRowProps(field, state);
  return row ? <GroupRow {...row} /> : null;
}

/** Catches what a view breaks while it is drawn, so that the rest of the screen keeps working. */
class Boundary extends Component<{ children: ReactNode }, { broken: boolean }> {
  state = { broken: false };
  static getDerivedStateFromError() {
    return { broken: true };
  }
  render() {
    return this.state.broken ? (
      <Text tone="danger">{t("plugin.broken")}</Text>
    ) : (
      this.props.children
    );
  }
}

/**
 * The nodes of a view, each with a key for React: its type and how many of that type came before it. A view's nodes
 * have no ids; so keyed, a form keeps its fields, and the one being typed in its focus, when a live answer adds or
 * drops a node of another type before it, such as a quote.
 */
const nodeKeys = (nodes: PluginNode[]) => {
  const seen: Record<string, number> = {};
  return nodes.map((n): [string, PluginNode] => {
    seen[n.type] = (seen[n.type] ?? 0) + 1;
    return [`${n.type}-${seen[n.type]}`, n];
  });
};

/** Scrolls an element that appears into view: an action's message or error, under a long form. */
const toView = (e: HTMLElement | null) =>
  e?.scrollIntoView({ block: "nearest" });

/** How long a live form waits after the user stops typing before it calls its view again. */
const liveDelay = 400;

/** A node's props, {} when the server sent none. */
const propsOf = (node: PluginNode): Record<string, unknown> => node.props ?? {};

/** Whether v is a node. */
const isPluginNode = (v: unknown): v is PluginNode =>
  v !== null &&
  typeof v === "object" &&
  typeof (v as { type?: unknown }).type === "string";

/** Whether v is a target. */
const isTarget = (v: unknown): v is Target =>
  v !== null && typeof v === "object";

/** The nodes a prop holds, none when it holds none. */
const nodesOf = (v: unknown): PluginNode[] =>
  Array.isArray(v) ? v.filter(isPluginNode) : [];

/** The options a prop holds, each {value, label} as a pair. */
const optionsOf = (v: unknown): [string, string][] => {
  if (!Array.isArray(v)) return [];
  return v.map((o): [string, string] => {
    if (o === null || typeof o !== "object") return ["", ""];
    const r = o as Record<string, unknown>;
    const label =
      typeof r.label === "string"
        ? r.label
        : Array.isArray(r.label)
          ? wordsText(r.label)
          : r.label == null
            ? ""
            : String(r.label);
    const value = typeof r.value === "string" ? r.value : String(r.value ?? "");
    return [value, label];
  });
};

/** The PiggyBank component a node names, if the app has it. */
const componentOf = (type: string) =>
  (
    PiggyBank as unknown as Record<
      string,
      ComponentType<Record<string, unknown>> | undefined
    >
  )[type];

/** A prop converted by its kind: words to their text, a target to running it, a node or nodes drawn, an item or items by their shape. */
function convertValue(ps: PropSpec, value: unknown, ctx: Ctx): unknown {
  switch (ps.kind) {
    case "words":
      return wordsText(value);
    case "node":
      return isPluginNode(value) ? (
        <NodeView node={value} ctx={ctx} />
      ) : undefined;
    case "nodes":
      return Array.isArray(value) ? (
        <TreeView nodes={nodesOf(value)} ctx={ctx} />
      ) : undefined;
    case "options":
      return optionsOf(value);
    case "item":
      return convertObject(ps.shape, value, ctx);
    case "items": {
      if (!Array.isArray(value)) return undefined;
      return value.map((item, i) => {
        const converted = convertObject(ps.shape, item, ctx);
        if (!("id" in ps.shape)) converted.id = String(i);
        if (converted.onPress !== undefined) converted.disabled = ctx.busy;
        return converted;
      });
    }
    case "target":
      return isTarget(value) ? () => ctx.run(value) : undefined;
    default:
      return value;
  }
}

/** An item object converted by its shape. */
function convertObject(
  shape: Record<string, PropSpec>,
  value: unknown,
  ctx: Ctx,
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  if (value === null || typeof value !== "object" || Array.isArray(value))
    return out;
  const obj = value as Record<string, unknown>;
  for (const [name, ps] of Object.entries(shape)) {
    if (obj[name] === undefined) continue;
    const converted = convertValue(ps, obj[name], ctx);
    if (converted !== undefined) out[name] = converted;
  }
  return out;
}

/** A node's props converted by its spec. */
function convertProps(
  node: PluginNode,
  spec: { props: Record<string, PropSpec> },
  ctx: Ctx,
): Record<string, unknown> {
  const props = propsOf(node);
  const out: Record<string, unknown> = {};
  for (const [name, ps] of Object.entries(spec.props)) {
    if (props[name] === undefined) continue;
    const converted = convertValue(ps, props[name], ctx);
    if (converted !== undefined) out[name] = converted;
  }
  return out;
}

/** The nodes of a view, each drawn by NodeView. */
function TreeView({ nodes, ctx }: { nodes: PluginNode[]; ctx: Ctx }) {
  return (
    <>
      {nodeKeys(nodes).map(([key, node]) => (
        <NodeView key={key} node={node} ctx={ctx} />
      ))}
    </>
  );
}

/** One node of a view, drawn with the PiggyBank component it names; run opens or runs a target in the same frame. */
function NodeView({
  node,
  ctx,
  inGroup = false,
}: {
  node: PluginNode;
  ctx: Ctx;
  inGroup?: boolean;
}) {
  const spec = PiggyBank.pluginSpecs[node.type];
  if (!spec) return null; // a component this app does not know yet
  const props = propsOf(node);
  switch (node.type) {
    case "Figure": {
      const Component = componentOf(node.type);
      if (!Component) return null;
      return (
        <Component
          {...convertProps(node, spec, ctx)}
          directionLabels={directionLabels}
        />
      );
    }
    case "Group": {
      const title =
        props.title !== undefined ? wordsText(props.title) : undefined;
      const note = props.note !== undefined ? wordsText(props.note) : undefined;
      return (
        <Group
          {...(title !== undefined ? { title } : {})}
          {...(note !== undefined ? { note } : {})}
        >
          {nodeKeys(nodesOf(props.children)).map(([key, child]) => (
            <NodeView key={key} node={child} ctx={ctx} inGroup />
          ))}
        </Group>
      );
    }
    case "Form": {
      const onSubmit = isTarget(props.onSubmit) ? props.onSubmit : undefined;
      return (
        <Form
          // A live form without a submit sends nothing to check.
          noValidate={!onSubmit}
          onSubmit={() => {
            if (onSubmit) ctx.submit(onSubmit);
          }}
          {...(props.label !== undefined
            ? { label: wordsText(props.label) }
            : {})}
        >
          <TreeView nodes={nodesOf(props.children)} ctx={ctx} />
        </Form>
      );
    }
    case "Submit":
      return (
        <Submit
          pending={ctx.busy}
          {...(props.danger === true ? { danger: true } : {})}
        >
          {wordsText(props.children)}
        </Submit>
      );
    case "TextField":
    case "MoneyField":
    case "DateField":
    case "SelectField":
    case "AccountField":
    case "PortfolioField": {
      const field = fieldsOf([node])[0];
      if (!field) return null;
      return inGroup ? (
        <GroupField field={field} state={ctx.form} />
      ) : (
        <FieldView field={field} state={ctx.form} />
      );
    }
    case "AmountField": {
      const field = fieldsOf([node])[0];
      if (!field) return null;
      if (inGroup) return <GroupField field={field} state={ctx.form} />;
      const value =
        ctx.form.typed[field.name] ?? startText(field, ctx.form.typing);
      return (
        <AmountField
          name={`plugin-${field.name}`}
          label={field.label}
          value={value}
          onChange={(text) => ctx.form.type(field.name, text)}
          required={field.required}
          error={ctx.form.errors[field.name]}
          locale={ctx.form.typing.locale}
          formatMessage={(example) => t("field.amount.format", { example })}
          currency={null}
        />
      );
    }
    case "RadioList": {
      const field = fieldsOf([node])[0];
      if (!field) return null;
      return (
        <RadioList
          legend={wordsText(props.legend)}
          name={`plugin-${field.name}`}
          value={
            ctx.form.typed[field.name] ?? startText(field, ctx.form.typing)
          }
          options={field.options}
          required={field.required}
          error={ctx.form.errors[field.name]}
          onChange={(v) => ctx.form.type(field.name, v)}
        />
      );
    }
    case "SegmentedControl": {
      const field = fieldsOf([node])[0];
      if (!field) return null;
      return (
        <SegmentedControl
          legend={wordsText(props.legend)}
          name={`plugin-${field.name}`}
          value={
            ctx.form.typed[field.name] ?? startText(field, ctx.form.typing)
          }
          options={field.options}
          fill={props.fill === true}
          onChange={(v) => ctx.form.type(field.name, v)}
        />
      );
    }
    case "Switch": {
      const field = fieldsOf([node])[0];
      if (!field) return null;
      if (inGroup) return <GroupField field={field} state={ctx.form} />;
      const text =
        ctx.form.typed[field.name] ?? startText(field, ctx.form.typing);
      return (
        <Switch
          name={`plugin-${field.name}`}
          label={wordsText(props.label)}
          checked={text === "true"}
          onChange={(checked) =>
            ctx.form.type(field.name, checked ? "true" : "false")
          }
        />
      );
    }
    case "PageHeader": {
      const Component = componentOf(node.type);
      if (!Component) return null;
      const converted = convertProps(node, spec, ctx);
      // Only a page's header carries the trail; a frame and a sheet draw their own Back.
      if (ctx.canGoBack && ctx.chrome === "page") converted.trail = ctx.trail;
      return <Component {...converted} />;
    }
    default: {
      const Component = componentOf(node.type);
      if (!Component) return null;
      const converted = convertProps(node, spec, ctx);
      if (
        (node.type === "Button" || node.type === "IconButton") &&
        typeof converted.onPress === "function"
      )
        converted.disabled = ctx.busy;
      return <Component {...converted} />;
    }
  }
}

/**
 * A plugin's view in its frame, in one of three chromes. As a "frame" (panels, Add transaction), as today: a
 * section headed by the plugin's name over one card of the view's nodes, with Back. As a "page" (a plugin's own tab):
 * no section or card, a stack of the nodes under a level-1 heading of title, unless the first node is a PageHeader,
 * which then carries Back. As a "sheet": a stack of the nodes, with Back, inside a sheet that titles it. A button, a
 * row or a form's submit with a view target opens that view in the same frame, with Back; with an action target, it
 * runs the action with the values of the view's fields and the flow's key, and follows its result: close (onClose, or
 * without one back to the first view, loaded again), a message over the view, errors beside the fields, another view,
 * or the view afresh; close and refresh refresh the screens behind, as after the core's own forms. In a sheet, a close
 * refreshes what is under the sheet first. A target with a confirmation asks first in a ConfirmSheet, and a view target
 * with a sheet title opens in a sheet over this frame. A live form calls its view again with the values a moment after
 * the user stops typing, keeping what they typed. Account and portfolio
 * fields offer the user's own, and start on params' accountId and portfolioId, the place the flow was opened from. A
 * view that cannot be loaded, that the server refused, or that breaks while drawn shows why in the frame, with Retry.
 * With hideEmpty, as an Account panel is, nothing is drawn, frame included, while the first view loads, or when it
 * has no nodes: a plugin shows nothing where it has nothing to say.
 */
export function PluginFrame({
  pluginId,
  plugin,
  view,
  params,
  onClose,
  hideEmpty = false,
  chrome = "frame",
  title,
  values: initialValues,
}: {
  pluginId: string;
  plugin: string;
  view: string;
  params: Record<string, string>;
  onClose?: () => void;
  hideEmpty?: boolean;
  chrome?: "frame" | "page" | "sheet";
  title?: string;
  values?: Values;
}) {
  const me = useQuery(meQuery).data;
  // The flow's key, sent with each of its actions, so that a plugin writes once for a repeated click or a retry; new
  // when the flow starts afresh after a close or a refresh in a frame that stays. The stack is the views it has open;
  // and the current view's fields as typed, the values its live form last sent, its field errors and its message.
  const [state, dispatch] = useReducer(flow, undefined, () =>
    startFlow(newKey()),
  );
  const { stack, typed, live, errors, message, flowKey } = state;
  // A target a sheet or a confirmation is open for, if any: the sheet's target, with what was typed when a form's
  // submit opened it, or the target confirmed first (with values likewise, so its action is sent with them).
  const [sheetTarget, setSheetTarget] = useState<{
    target: Target;
    values: Values | null;
  } | null>(null);
  const [confirmTarget, setConfirmTarget] = useState<{
    target: Target;
    withValues: boolean;
  } | null>(null);
  const shown: Shown = stack.at(-1) ?? {
    view,
    params,
    values: initialValues ?? null,
  };
  const values = live ?? shown.values;
  const query = useQuery({
    queryKey: ["plugin-view", pluginId, shown.view, shown.params, values],
    queryFn: () =>
      api<PluginView>(
        "POST",
        `/api/v1/plugins/${encodeURIComponent(pluginId)}/views/${encodeURIComponent(shown.view)}`,
        { params: shown.params, values },
      ),
    // While a live form calls its view again, the view stays as it was, so that the field being typed in stays.
    placeholderData: (previous, previousQuery) =>
      previousQuery &&
      JSON.stringify(previousQuery.queryKey.slice(0, 4)) ===
        JSON.stringify(["plugin-view", pluginId, shown.view, shown.params])
        ? previous
        : undefined,
    retry: false, // a plugin that failed or timed out is not asked again by itself
  });
  const nodes = query.data?.nodes ?? [];
  const rootLabel = title ?? plugin;
  const fields = fieldsOf(nodes);
  // The user's accounts and portfolios, once a view has a field that offers them.
  const places = fields.some(
    (f) => f.kind === "account" || f.kind === "portfolio",
  );
  const accounts = useQuery({ ...accountsQuery, enabled: places });
  const brokerages = useQuery({ ...brokeragesQuery, enabled: places });
  const portfolios = useQuery({ ...portfoliosQuery, enabled: places });
  const placesLoading =
    places &&
    (accounts.isPending || brokerages.isPending || portfolios.isPending);
  const typing: Typing = {
    locale: me?.locale ?? "en-GB",
    today: todayIn(me?.timeZone ?? "UTC"),
    accounts: accounts.data?.items ?? [],
    brokerages: brokerages.data?.items ?? [],
    portfolios: portfolios.data?.items ?? [],
    opened: params,
  };
  const formLive = isLive(nodes);
  const sent = exactValues(fields, typed, typing);
  // A live form calls its view again once the user has stopped typing for a moment.
  const pending = JSON.stringify(sent);
  useEffect(() => {
    if (!formLive || Object.keys(typed).length === 0) return;
    const next = JSON.parse(pending) as Values;
    if (JSON.stringify(next) === JSON.stringify(live ?? shown.values ?? {}))
      return;
    const timer = setTimeout(
      () => dispatch({ type: "live", values: next }),
      liveDelay,
    );
    return () => clearTimeout(timer);
  }, [formLive, typed, pending, live, shown.values]);

  const queryClient = useQueryClient();
  /** Shows next's last view afresh: nothing typed, no errors, no message. */
  function go(next: Shown[]) {
    dispatch({ type: "go", stack: next });
    action.reset();
  }
  const action = useMutation({
    mutationFn: ({
      name,
      params,
    }: {
      name: string;
      params: Target["params"];
    }) =>
      api<ActionResult>(
        "POST",
        `/api/v1/plugins/${encodeURIComponent(pluginId)}/actions/${encodeURIComponent(name)}`,
        { params, values: sent, flowKey },
      ),
    onSuccess: async (result) => {
      dispatch({
        type: "result",
        result,
        hasOnClose: Boolean(onClose),
        newKey: newKey(),
        parentTitle: viewTitle(nodes, rootLabel),
      });
      switch (result.type) {
        case "close":
          if (chrome === "sheet" && onClose) {
            // What is under the sheet refreshes too, as the sheet's view may have changed it.
            await Promise.all([
              refetchLedger(queryClient),
              queryClient.invalidateQueries({
                queryKey: ["plugin-view", pluginId],
              }),
            ]);
            onClose();
          } else if (onClose) {
            await refetchLedger(queryClient);
            onClose();
          } else {
            // A frame that stays, a panel's, returns to its first view and loads it again, as what the action
            // changed may change it too: a panel whose plugin removed what it showed may have nothing left to show.
            action.reset();
            await Promise.all([
              refetchLedger(queryClient),
              queryClient.invalidateQueries({
                queryKey: ["plugin-view", pluginId],
              }),
            ]);
          }
          return;
        case "view":
          action.reset();
          return;
        case "refresh":
          action.reset();
          await Promise.all([
            refetchLedger(queryClient),
            queryClient.invalidateQueries({
              queryKey: ["plugin-view", pluginId],
            }),
          ]);
          return;
        case "message":
        case "fieldErrors":
          return;
      }
    },
  });
  /** Opens target's view, with values when a form's submit opens it, or runs its action. */
  const execute = (target: Target, withValues = false) => {
    dispatch({ type: "cleared" });
    if (target.view)
      go([
        ...stack,
        {
          view: target.view,
          params: target.params,
          values: withValues ? sent : null,
          parentTitle: viewTitle(nodes, rootLabel),
        },
      ]);
    else if (target.action)
      action.mutate({ name: target.action, params: target.params });
  };
  /**
   * Runs a target as asked: with a confirmation, first in a ConfirmSheet; with a sheet title on a view target, in a
   * sheet over this frame; otherwise at once.
   */
  const runWith = (target: Target, withValues = false) => {
    // Nothing runs while an action is pending, whatever control asked.
    if (action.isPending) return;
    if (target.confirm) {
      setConfirmTarget({ target, withValues });
      return;
    }
    if (target.sheet && target.view) {
      setSheetTarget({ target, values: withValues ? sent : null });
      return;
    }
    execute(target, withValues);
  };
  const run = (target: Target) => runWith(target);
  const canGoBack = stack.length > 0;
  const goBack = () => go(stack.slice(0, -1));
  const crumbs: Crumb[] =
    chrome === "page" && canGoBack
      ? trailOf(stack, rootLabel).map(({ label, depth }) => ({
          label,
          onPress: () => go(stack.slice(0, depth)),
        }))
      : [];
  const form: FormState = {
    typing,
    typed,
    errors,
    busy: action.isPending,
    type: (name, text) => {
      dispatch({ type: "typed", name, text });
    },
  };
  const submit = (target: Target) => {
    // A decimal the user's format cannot read is said beside its field, and nothing is sent.
    const wrong = fields.filter(
      (field) =>
        field.kind === "decimal" &&
        (typed[field.name] ?? startText(field, typing)).trim() !== "" &&
        readDecimal(
          typed[field.name] ?? startText(field, typing),
          typing.locale,
        ) === null,
    );
    if (wrong.length > 0) {
      const example = t("plugin.decimal", {
        example: decimalText("1234.5", typing.locale),
      });
      dispatch({
        type: "refused",
        errors: Object.fromEntries(wrong.map((w) => [w.name, example])),
      });
      return;
    }
    dispatch({ type: "submitted" });
    runWith(target, true);
  };
  const ctx: Ctx = {
    form,
    busy: action.isPending,
    chrome,
    run: (target) => run(target),
    submit,
    canGoBack,
    goBack,
    trail: crumbs,
  };

  // With hideEmpty, the first view draws nothing while it loads, or when it answered no nodes; an error, or an
  // action's message, still shows the frame.
  if (
    hideEmpty &&
    stack.length === 0 &&
    !message &&
    !action.error &&
    (query.isPending || (!query.isError && nodes.length === 0))
  )
    return null;

  const backButton = canGoBack ? (
    <Button variant="text" onPress={goBack}>
      {t("plugin.back")}
    </Button>
  ) : null;

  let body: ReactNode;
  let pageHeaderNode: PluginNode | undefined;
  if (query.isPending || (placesLoading && !query.isError))
    body = <Skeleton label={t("section.loading")} />;
  else if (query.isError)
    body = (
      <Inline justify="between">
        <Text tone="danger">
          {query.error instanceof ApiError
            ? query.error.message
            : t("section.error")}
        </Text>
        <Button onPress={() => query.refetch()}>{t("section.retry")}</Button>
      </Inline>
    );
  else {
    let bodyNodes = nodes;
    if (chrome === "page" && firstIs(nodes, "PageHeader")) {
      pageHeaderNode = nodes[0];
      bodyNodes = nodes.slice(1);
    }
    body = (
      <Boundary key={JSON.stringify([shown.view, shown.params])}>
        <TreeView nodes={bodyNodes} ctx={ctx} />
        {/* Under the nodes, where the button that ran the action usually is. */}
        {message && (
          <Text ref={toView} role="status" variant="body-strong">
            {message}
          </Text>
        )}
        {action.error && (
          <Text ref={toView} role="alert" tone="danger">
            {action.error instanceof ApiError
              ? action.error.message
              : t("section.error")}
          </Text>
        )}
      </Boundary>
    );
  }

  // The sheet and the confirmation a target asked for, over this frame: the sheet holds a fresh frame of the same
  // plugin in a sheet; confirming runs the action (or opens the view) and closes the confirmation. A sheet closes
  // only itself: its close compares the target it opened with, so a late close from a dismissed sheet's action does
  // not close a sheet opened after it.
  const captured = sheetTarget?.target;
  const closeSheet = () =>
    setSheetTarget((cur) => (cur?.target === captured ? null : cur));
  const overlays = (
    <>
      <ConfirmSheet
        title={confirmTarget?.target.confirm?.title ?? ""}
        line={confirmTarget?.target.confirm?.line ?? ""}
        confirmLabel={confirmTarget?.target.confirm?.label ?? ""}
        open={confirmTarget !== null}
        pending={action.isPending}
        onClose={() => setConfirmTarget(null)}
        onConfirm={() => {
          const pendingTarget = confirmTarget;
          setConfirmTarget(null);
          if (pendingTarget)
            execute(pendingTarget.target, pendingTarget.withValues);
        }}
      />
      <Sheet
        title={sheetTarget?.target.sheet ?? ""}
        open={sheetTarget !== null}
        onClose={closeSheet}
      >
        {sheetTarget?.target.view && (
          <PluginFrame
            chrome="sheet"
            pluginId={pluginId}
            plugin={plugin}
            view={sheetTarget.target.view}
            params={sheetTarget.target.params ?? {}}
            values={sheetTarget.values ?? undefined}
            onClose={closeSheet}
          />
        )}
      </Sheet>
    </>
  );

  if (chrome === "page") {
    return (
      <>
        {pageHeaderNode ? (
          <NodeView node={pageHeaderNode} ctx={ctx} />
        ) : canGoBack ? (
          <PageHeader title={rootLabel} trail={crumbs} />
        ) : (
          title && <PageHeader title={title} />
        )}
        <Stack gap="section">{body}</Stack>
        {overlays}
      </>
    );
  }
  if (chrome === "sheet") {
    return (
      <>
        <Stack gap="base">
          {backButton}
          {body}
        </Stack>
        {overlays}
      </>
    );
  }
  return (
    <>
      <Section
        title={plugin}
        label={t("plugin.frame", { plugin })}
        badge={<Badge>{t("plugin.badge")}</Badge>}
        busy={query.isPending || query.isFetching || action.isPending}
        framed={false}
        actions={
          canGoBack ? (
            <Button variant="text" onPress={goBack}>
              {t("plugin.back")}
            </Button>
          ) : undefined
        }
      >
        <Card padded>
          <Stack gap="base">{body}</Stack>
        </Card>
      </Section>
      {overlays}
    </>
  );
}
