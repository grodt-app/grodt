import type { ActionResult } from "./api.gen";

/** Values by field name: as typed, or as sent. */
export type Values = Record<string, string>;

/** A view the frame shows: its name, its parameters, and the values a form's submit opened it with. */
export type Shown = {
  view: string;
  params: Record<string, string> | null;
  values: Values | null;
  parentTitle?: string;
};

/**
 * What the frame keeps from one view to the next: the views it has open, the current view's fields as typed, the
 * values its live form last sent, its field errors and its message, and the flow's key.
 */
export type FlowState = {
  stack: Shown[];
  typed: Values;
  live: Values | null;
  errors: Values;
  message: string | null;
  flowKey: string;
};

/** A flow as the frame starts it: no view open yet, nothing typed, and the key its actions are sent with. */
export const startFlow = (flowKey: string): FlowState => ({
  stack: [],
  typed: {},
  live: null,
  errors: {},
  message: null,
  flowKey,
});

/**
 * What happens in a flow: a view pushed, a field typed, a live answer, a refusal, a submit, a message cleared, or an
 * action's result.
 */
export type FlowEvent =
  | { type: "go"; stack: Shown[] }
  | { type: "typed"; name: string; text: string }
  | { type: "live"; values: Values }
  | { type: "refused"; errors: Values }
  | { type: "submitted" }
  | { type: "cleared" }
  | {
      type: "result";
      result: ActionResult;
      hasOnClose: boolean;
      newKey: string;
      parentTitle: string;
    };

/** Shows next as the stack afresh: nothing typed, no live values, no errors and no message. */
const go = (state: FlowState, next: Shown[]): FlowState => ({
  ...state,
  stack: next,
  typed: {},
  live: null,
  errors: {},
  message: null,
});

/** The state after event: each transition a function of the state before it, and nothing else. */
export function flow(state: FlowState, event: FlowEvent): FlowState {
  switch (event.type) {
    case "go":
      return go(state, event.stack);
    case "typed": {
      const errors = { ...state.errors };
      delete errors[event.name];
      return {
        ...state,
        typed: { ...state.typed, [event.name]: event.text },
        errors,
      };
    }
    case "live":
      return { ...state, live: event.values };
    case "refused":
      return { ...state, errors: event.errors };
    case "submitted":
      return { ...state, errors: {} };
    case "cleared":
      return { ...state, message: null };
    case "result":
      switch (event.result.type) {
        case "close":
          // With onClose the frame closes; without one it stays and goes back to its first view, loaded again.
          return event.hasOnClose
            ? state
            : { ...go(state, []), flowKey: event.newKey };
        case "message":
          return { ...state, message: event.result.text };
        case "fieldErrors":
          return { ...state, errors: event.result.fields ?? {} };
        case "view":
          return go(state, [
            ...state.stack,
            {
              view: event.result.view,
              params: event.result.params,
              values: null,
              parentTitle: event.parentTitle,
            },
          ]);
        case "refresh":
          return { ...go(state, state.stack), flowKey: event.newKey };
      }
  }
}

/** Each entry of the stack in order, labelled by the tab's root name, then its parent view's title. */
export function trailOf(
  stack: Shown[],
  rootLabel: string,
): { label: string; depth: number }[] {
  return stack.map((shown, depth) => ({
    label: depth === 0 ? rootLabel : (shown.parentTitle ?? rootLabel),
    depth,
  }));
}
