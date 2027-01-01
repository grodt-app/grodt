// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { ChoiceList } from "./ChoiceList";

afterEach(cleanup);

test("one button per choice, named by its title, calling onPress", () => {
  const onPress = vi.fn();
  render(
    <ChoiceList
      choices={[
        { id: "one", title: "Portfolio", onPress },
        { id: "two", title: "Account", onPress: () => {} },
      ]}
    />,
  );
  expect(screen.getAllByRole("button")).toHaveLength(2);
  fireEvent.click(screen.getByRole("button", { name: "Portfolio" }));
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("a choice with a label is named by it, not by its title and detail", () => {
  render(
    <ChoiceList
      choices={[
        {
          id: "one",
          title: "Buy",
          detail: "Units of a fund",
          label: "Buy",
          onPress: () => {},
        },
      ]}
    />,
  );
  expect(screen.getByRole("button", { name: "Buy" })).toBeTruthy();
});

test("a detail a choice describes is its description, kept out of its name", () => {
  render(
    <ChoiceList
      choices={[
        {
          id: "one",
          title: "Buy",
          detail: "Units of a fund",
          label: "Buy",
          described: true,
          onPress: () => {},
        },
      ]}
    />,
  );
  const button = screen.getByRole("button", { name: "Buy" });
  const description = document.getElementById(
    button.getAttribute("aria-describedby") ?? "",
  );
  expect(description?.textContent).toBe("Units of a fund");
  expect(description?.id).not.toBe("");
});

test("each choice ends in a chevron", () => {
  render(
    <ChoiceList
      choices={[
        { id: "one", title: "Portfolio", onPress: () => {} },
        {
          id: "two",
          title: "Account",
          detail: "A bank or a broker",
          onPress: () => {},
        },
      ]}
    />,
  );
  for (const button of screen.getAllByRole("button")) {
    expect(button.querySelector("svg")).not.toBeNull();
  }
});
