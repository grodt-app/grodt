// @vitest-environment node
import { expect, test } from "vitest";
import { goOf } from "./plugin-go";
import type { PluginSpec } from "./plugin-spec";

const specs: Record<string, PluginSpec> = {
  Section: {
    component: "Section",
    props: {
      title: { kind: "words" },
      badge: { kind: "node" },
      framed: { kind: "bool", default: true },
    },
  },
  Badge: {
    component: "Badge",
    props: {
      children: { kind: "words", required: true },
    },
  },
  Heading: {
    component: "Heading",
    props: {
      level: { kind: "enum", values: [1, 2, 3], required: true },
      children: { kind: "words", required: true },
    },
  },
  List: {
    component: "List",
    props: {
      items: {
        kind: "items",
        required: true,
        shape: {
          title: { kind: "words", required: true },
          onPress: { kind: "target" },
        },
      },
    },
  },
};

test("goOf builds a Section with its title and badge, one field per line", () => {
  expect(
    goOf(
      {
        type: "Section",
        props: {
          title: [{ text: "2025" }],
          badge: {
            type: "Badge",
            props: { children: [{ text: "Three-year period" }] },
          },
        },
      },
      specs,
    ),
  ).toBe(
    'sdk.Section{\n\tTitle: sdk.W("2025"),\n\tBadge: sdk.Badge{Children: sdk.W("Three-year period")},\n}',
  );
});

test("goOf builds a List with one item and an onPress", () => {
  expect(
    goOf(
      {
        type: "List",
        props: {
          items: [
            {
              title: [{ text: "Refresh" }],
              onPress: { view: "detail" },
            },
          ],
        },
      },
      specs,
    ),
  ).toBe(
    'sdk.List{\n\tItems: []sdk.ListItem{\n\t\t{\n\t\t\tTitle: sdk.W("Refresh"),\n\t\t\tOnPress: sdk.ViewTarget("detail", nil),\n\t\t},\n\t},\n}',
  );
});

test("goOf builds a Section with framed false as a pointer", () => {
  expect(
    goOf(
      {
        type: "Section",
        props: { title: [{ text: "Accounts" }], framed: false },
      },
      specs,
    ),
  ).toBe(
    'sdk.Section{\n\tTitle: sdk.W("Accounts"),\n\tFramed: sdk.Ptr(false),\n}',
  );
});

test("goOf builds a Heading with level 2", () => {
  expect(
    goOf(
      {
        type: "Heading",
        props: {
          level: 2,
          children: [{ text: "Holdings" }],
        },
      },
      specs,
    ),
  ).toBe('sdk.Heading{\n\tLevel: 2,\n\tChildren: sdk.W("Holdings"),\n}');
});
