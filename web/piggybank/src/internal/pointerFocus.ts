import type { FocusEvent, KeyboardEvent, PointerEvent } from "react";

let lastInput: "pointer" | "keyboard" = "keyboard";

if (typeof document !== "undefined") {
  document.addEventListener(
    "pointerdown",
    () => {
      lastInput = "pointer";
    },
    true,
  );
  document.addEventListener(
    "keydown",
    () => {
      lastInput = "keyboard";
    },
    true,
  );
}

/**
 * Gives focus back to element, as a menu or sheet does when it closes: after a tap or click the
 * element is marked data-pointer so that it draws no ring; after a key it draws the ring.
 */
export function returnFocus(element: HTMLElement | null | undefined) {
  if (!element) return;
  if (lastInput === "pointer") {
    element.dataset.pointer = "true";
    const clear = () => {
      delete element.dataset.pointer;
      element.removeEventListener("blur", clear);
      element.removeEventListener("keydown", clear);
    };
    element.addEventListener("blur", clear);
    element.addEventListener("keydown", clear);
  }
  element.focus();
}

/**
 * Handlers for a control whose focus ring follows the keyboard, not the pointer: a pointer press marks the element
 * `data-pointer` (styles hide its ring only then), and a key press or leaving removes the mark. A press that did not
 * focus the element loses the mark on pointerup or pointercancel, and a keyup removes a mark a Tab that just reached
 * the element would otherwise leave behind.
 */
export function usePointerFocus() {
  const release = (event: PointerEvent<HTMLElement>) => {
    if (document.activeElement !== event.currentTarget) {
      delete event.currentTarget.dataset.pointer;
    }
  };
  return {
    onPointerDown: (event: PointerEvent<HTMLElement>) => {
      event.currentTarget.dataset.pointer = "true";
    },
    onPointerUp: release,
    onPointerCancel: release,
    onKeyDown: (event: KeyboardEvent<HTMLElement>) => {
      delete event.currentTarget.dataset.pointer;
    },
    onKeyUp: (event: KeyboardEvent<HTMLElement>) => {
      delete event.currentTarget.dataset.pointer;
    },
    onBlur: (event: FocusEvent<HTMLElement>) => {
      delete event.currentTarget.dataset.pointer;
    },
  };
}
