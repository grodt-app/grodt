// @vitest-environment node
import { expect, test } from "vitest";
import {
  definePlugin,
  type PluginSpec,
  schemaOf,
  shapeOf,
} from "./plugin-spec";

const beta: PluginSpec = {
  component: "Beta",
  field: "text",
  props: {
    rows: {
      kind: "items",
      required: true,
      shape: {
        b: { kind: "words" },
        a: { kind: "enum", values: ["x", "y"] },
      },
    },
  },
};

const alpha: PluginSpec = {
  component: "Alpha",
  props: {
    zebra: { kind: "words", required: true, doc: "last" },
    apple: { kind: "enum", values: [2, 1] },
  },
  example: {
    name: "Example",
    node: { type: "Alpha", props: { zebra: [{ text: "Z" }] } },
  },
};

test("schemaOf sorts components, props and shapes and leaves out absent keys and the example", () => {
  expect(schemaOf([beta, alpha], ["plus", "home"])).toBe(`{
  "icons": [
    "home",
    "plus"
  ],
  "components": {
    "Alpha": {
      "props": {
        "apple": {
          "kind": "enum",
          "values": [
            2,
            1
          ]
        },
        "zebra": {
          "kind": "words",
          "required": true,
          "doc": "last"
        }
      }
    },
    "Beta": {
      "field": "text",
      "props": {
        "rows": {
          "kind": "items",
          "required": true,
          "shape": {
            "a": {
              "kind": "enum",
              "values": [
                "x",
                "y"
              ]
            },
            "b": {
              "kind": "words"
            }
          }
        }
      }
    }
  }
}
`);
});

test("schemaOf writes a bool default after required", () => {
  const out = schemaOf(
    [
      {
        component: "Gamma",
        props: { framed: { kind: "bool", required: true, default: true } },
      },
    ],
    [],
  );
  expect(out).toContain('"default": true');
  expect(out.indexOf('"required"')).toBeLessThan(out.indexOf('"default"'));
});

test("schemaOf throws naming a duplicate component", () => {
  expect(() => schemaOf([beta, beta], [])).toThrow("Beta");
});

test("definePlugin omits an undefined field and shapeOf returns the shape", () => {
  const shape = shapeOf<{ title: string }>({ title: { kind: "words" } });
  expect(shape).toEqual({ title: { kind: "words" } });
  expect(
    definePlugin<{ title: string }>("Alpha", {
      props: { title: { kind: "words" } },
    }),
  ).toEqual({ component: "Alpha", props: { title: { kind: "words" } } });
  expect(
    definePlugin<{ title: string }>("Beta", {
      field: "text",
      props: { title: { kind: "words" } },
    }),
  ).toEqual({
    component: "Beta",
    field: "text",
    props: { title: { kind: "words" } },
  });
  const example = {
    name: "Example",
    node: { type: "Alpha", props: { title: [{ text: "T" }] } },
  };
  expect(
    definePlugin<{ title: string }>("Alpha", {
      props: { title: { kind: "words" } },
      example,
    }),
  ).toEqual({
    component: "Alpha",
    props: { title: { kind: "words" } },
    example,
  });
});
