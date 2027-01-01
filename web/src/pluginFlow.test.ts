import { expect, test } from "vitest";
import type { ActionResult } from "./api.gen";
import {
  type FlowEvent,
  type FlowState,
  flow,
  startFlow,
  trailOf,
} from "./pluginFlow";

/** A state with every field filled: a view open, its form typed in, a live answer and an error, a message, a key. */
const filled: FlowState = {
  stack: [{ view: "a", params: { id: "1" }, values: { amount: "1" } }],
  typed: { amount: "2" },
  live: { amount: "3" },
  errors: { amount: "not a number" },
  message: "saved",
  flowKey: "old",
};

/** A result event, with a new flow key and, by default, no onClose on the frame. */
const result = (
  r: ActionResult,
  hasOnClose = false,
  newKey = "new",
  parentTitle = "parent",
): FlowEvent => ({
  type: "result",
  result: r,
  hasOnClose,
  newKey,
  parentTitle,
});

test("a flow starts on no view, nothing typed, no live values, errors or message", () => {
  expect(startFlow("key")).toEqual({
    stack: [],
    typed: {},
    live: null,
    errors: {},
    message: null,
    flowKey: "key",
  });
});

test("each event moves the state, and nothing else", () => {
  const cases: [string, FlowState, FlowEvent, FlowState][] = [
    [
      "go shows the new stack and clears the rest",
      filled,
      { type: "go", stack: [{ view: "b", params: null, values: null }] },
      {
        ...startFlow("old"),
        stack: [{ view: "b", params: null, values: null }],
      },
    ],
    [
      "typed sets the text and clears that field's error only",
      {
        ...filled,
        typed: { amount: "2", note: "x" },
        errors: { amount: "bad", note: "long" },
      },
      { type: "typed", name: "amount", text: "5" },
      {
        ...filled,
        typed: { amount: "5", note: "x" },
        errors: { note: "long" },
      },
    ],
    [
      "live takes the values a live form sent",
      filled,
      { type: "live", values: { amount: "9" } },
      { ...filled, live: { amount: "9" } },
    ],
    [
      "refused takes the errors the server named",
      filled,
      { type: "refused", errors: { amount: "too big" } },
      { ...filled, errors: { amount: "too big" } },
    ],
    [
      "submitted clears the errors",
      filled,
      { type: "submitted" },
      { ...filled, errors: {} },
    ],
    [
      "cleared removes the message and nothing else",
      filled,
      { type: "cleared" },
      { ...filled, message: null },
    ],
    [
      "a close with onClose leaves the state as it was",
      filled,
      result({ type: "close" }, true),
      filled,
    ],
    [
      "a close without onClose empties the stack and takes the new key",
      filled,
      result({ type: "close" }),
      startFlow("new"),
    ],
    [
      "a message takes the text",
      filled,
      result({ type: "message", text: "done" }),
      { ...filled, message: "done" },
    ],
    [
      "field errors take the fields the server named",
      filled,
      result({ type: "fieldErrors", fields: { amount: "too big" } }),
      { ...filled, errors: { amount: "too big" } },
    ],
    [
      "field errors without fields clear them",
      filled,
      result({ type: "fieldErrors", fields: null }),
      { ...filled, errors: {} },
    ],
    [
      "a view is pushed and the rest cleared",
      filled,
      result({ type: "view", view: "b", params: { id: "2" } }),
      {
        ...startFlow("old"),
        stack: [
          ...filled.stack,
          {
            view: "b",
            params: { id: "2" },
            values: null,
            parentTitle: "parent",
          },
        ],
      },
    ],
    [
      "a refresh keeps the stack, clears the rest, and takes the new key",
      filled,
      result({ type: "refresh" }),
      { ...startFlow("new"), stack: filled.stack },
    ],
  ];
  for (const [name, state, event, expected] of cases)
    expect(flow(state, event), name).toEqual(expected);
});

test("trailOf labels the stack's entry at each depth from the root and parent titles", () => {
  expect(trailOf([], "Root")).toEqual([]);
  expect(trailOf([{ view: "a", params: null, values: null }], "Root")).toEqual([
    { label: "Root", depth: 0 },
  ]);
  expect(
    trailOf(
      [
        { view: "a", params: null, values: null, parentTitle: "A" },
        { view: "b", params: null, values: null, parentTitle: "B" },
        { view: "c", params: null, values: null, parentTitle: "C" },
      ],
      "Root",
    ),
  ).toEqual([
    { label: "Root", depth: 0 },
    { label: "B", depth: 1 },
    { label: "C", depth: 2 },
  ]);
  expect(
    trailOf(
      [
        { view: "a", params: null, values: null, parentTitle: "A" },
        { view: "b", params: null, values: null },
      ],
      "Root",
    ),
  ).toEqual([
    { label: "Root", depth: 0 },
    { label: "Root", depth: 1 },
  ]);
});

test("a view result keeps the parent title the event carries", () => {
  const next = flow(
    filled,
    result({ type: "view", view: "b", params: null }, false, "new", "Detail"),
  );
  expect(next.stack.at(-1)).toEqual({
    view: "b",
    params: null,
    values: null,
    parentTitle: "Detail",
  });
});
