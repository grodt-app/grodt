import { expect, test } from "vitest";
import type { PluginNode } from "./api.gen";
import { fieldsOf, firstIs, isLive, viewTitle, wordsText } from "./pluginTree";

/** One text value, as the server writes words. */
const w = (text: string) => [{ text }];

/** A node, with its props. */
const node = (type: string, props: PluginNode["props"]): PluginNode => ({
  type,
  props,
});

test("wordsText joins the texts of words, empty for a missing one", () => {
  expect(
    wordsText([
      { text: "Tax " },
      { text: "48 364 Ft", amount: "48364", currency: "HUF" },
    ]),
  ).toBe("Tax 48 364 Ft");
  expect(wordsText([{ amount: "1" }, null, { text: "x" }])).toBe("x");
  expect(wordsText(undefined)).toBe("");
  expect(wordsText(null)).toBe("");
});

test("fieldsOf finds fields at any depth, in order, skipping an unknown type", () => {
  const nodes: PluginNode[] = [
    node("Form", {
      children: [
        node("FieldGroup", {
          title: w("Details"),
          children: [
            node("TextField", {
              name: "note",
              label: w("Note"),
              hint: w("A short note."),
              required: true,
              defaultValue: "hi",
            }),
            node("Nope", {
              name: "skip",
              label: w("Skip"),
              children: [
                node("TextField", { name: "hidden", label: w("Hidden") }),
              ],
            }),
          ],
        }),
        node("AccountField", {
          name: "accountId",
          label: w("Account"),
          defaultValue: "a1",
        }),
        node("DateField", {
          name: "day",
          label: w("Day"),
          hint: w("Pick a day."),
          defaultValue: "2026-01-02",
          max: "2026-12-31",
        }),
        node("Switch", {
          name: "enabled",
          label: w("Enabled"),
          checked: true,
        }),
        node("RadioList", {
          name: "kind",
          legend: w("Kind"),
          value: "b",
          options: [
            { value: "a", label: "A" },
            { value: "b", label: "B" },
          ],
        }),
      ],
    }),
  ];
  expect(fieldsOf(nodes)).toEqual([
    {
      name: "note",
      kind: "text",
      label: "Note",
      required: true,
      defaultValue: "hi",
      options: [],
      hint: "A short note.",
      max: null,
    },
    {
      name: "accountId",
      kind: "account",
      label: "Account",
      required: false,
      defaultValue: "a1",
      options: [],
      hint: null,
      max: null,
    },
    {
      name: "day",
      kind: "date",
      label: "Day",
      required: false,
      defaultValue: "2026-01-02",
      options: [],
      hint: "Pick a day.",
      max: "2026-12-31",
    },
    {
      name: "enabled",
      kind: "bool",
      label: "Enabled",
      required: false,
      defaultValue: "true",
      options: [],
      hint: null,
      max: null,
    },
    {
      name: "kind",
      kind: "select",
      label: "Kind",
      required: false,
      defaultValue: "b",
      options: [
        ["a", "A"],
        ["b", "B"],
      ],
      hint: null,
      max: null,
    },
  ]);
});

test("fieldsOf walks a List item's node props, and a badge holds no field", () => {
  const nodes: PluginNode[] = [
    node("List", {
      items: [
        {
          title: w("Coupon"),
          badge: node("Badge", { children: w("New") }),
        },
      ],
    }),
  ];
  expect(fieldsOf(nodes)).toEqual([]);
  expect(
    fieldsOf([
      ...nodes,
      node("Form", {
        children: [
          node("SelectField", {
            name: "settlement",
            label: w("Paid from"),
            hint: w("Where it is paid from."),
            options: [{ value: "cash", label: "Cash" }],
          }),
        ],
      }),
    ]),
  ).toEqual([
    {
      name: "settlement",
      kind: "select",
      label: "Paid from",
      required: false,
      defaultValue: null,
      options: [["cash", "Cash"]],
      hint: "Where it is paid from.",
      max: null,
    },
  ]);
});

test("isLive finds a live Form at any depth", () => {
  expect(
    isLive([
      node("Stack", {
        children: [node("Form", { onChange: true, children: [] })],
      }),
    ]),
  ).toBe(true);
  expect(isLive([node("Form", { onChange: false, children: [] })])).toBe(false);
  expect(isLive([node("Form", { children: [] })])).toBe(false);
  expect(isLive([])).toBe(false);
});

test("firstIs says whether the first node is of the type", () => {
  const nodes = [node("Text", { children: w("Hi") })];
  expect(firstIs(nodes, "Text")).toBe(true);
  expect(firstIs(nodes, "Heading")).toBe(false);
  expect(firstIs([], "Text")).toBe(false);
});

test("viewTitle takes the title of a first PageHeader, else the fallback", () => {
  expect(
    viewTitle([node("PageHeader", { title: w("Holding") })], "Fallback"),
  ).toBe("Holding");
  expect(
    viewTitle(
      [
        node("Text", { children: w("Hi") }),
        node("PageHeader", { title: w("Holding") }),
      ],
      "Fallback",
    ),
  ).toBe("Fallback");
  expect(viewTitle([node("PageHeader", { title: w("") })], "Fallback")).toBe(
    "Fallback",
  );
  expect(viewTitle([], "Fallback")).toBe("Fallback");
});
