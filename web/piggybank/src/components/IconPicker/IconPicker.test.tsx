// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { IconPicker, type IconPickerGroup } from "./IconPicker";

afterEach(cleanup);

const groups: IconPickerGroup[] = [
  {
    label: "Money",
    choices: [
      { icon: "MdWallet", label: "Wallet" },
      { icon: "MdSavings", label: "Savings" },
    ],
  },
  {
    label: "Charts",
    choices: [{ icon: "MdTrendingUp", label: "Trending up" }],
  },
];

const none = { label: "Default", hint: "No icon of its own." };

function picker(
  value: "MdWallet" | "MdSavings" | "MdTrendingUp" | null,
  onChange = () => {},
  onChoose?: () => void,
) {
  return (
    <IconPicker
      name="icon"
      groups={groups}
      value={value}
      onChange={onChange}
      none={none}
      onChoose={onChoose}
    />
  );
}

test("the row for none is a radio named by its label and described by its hint", () => {
  render(picker(null));
  const radio = screen.getByRole("radio", { name: "Default" });
  const description = document.getElementById(
    radio.getAttribute("aria-describedby") ?? "",
  );
  expect(description?.textContent).toBe("No icon of its own.");
});

test("every icon is a radio named by its label, in its group", () => {
  render(picker(null));
  expect(
    screen.getByRole("group", { name: "Money" }).querySelectorAll("input")
      .length,
  ).toBe(2);
  expect(
    screen.getByRole("group", { name: "Charts" }).querySelectorAll("input")
      .length,
  ).toBe(1);
  for (const group of groups)
    for (const choice of group.choices)
      expect(screen.getByRole("radio", { name: choice.label })).toBeTruthy();
});

test("the chosen icon is the checked radio, and none for null", () => {
  render(picker("MdSavings"));
  expect(
    (screen.getByRole("radio", { name: "Savings" }) as HTMLInputElement)
      .checked,
  ).toBe(true);
  expect(
    (screen.getByRole("radio", { name: "Default" }) as HTMLInputElement)
      .checked,
  ).toBe(false);
});

test("choosing an icon or none tells the caller", () => {
  const onChange = vi.fn();
  render(picker("MdSavings", onChange));
  fireEvent.click(screen.getByRole("radio", { name: "Wallet" }));
  expect(onChange).toHaveBeenCalledWith("MdWallet");
  fireEvent.click(screen.getByRole("radio", { name: "Default" }));
  expect(onChange).toHaveBeenCalledWith(null);
});

test("a choice made with a pointer leaves the picker, a keyboard one stays", () => {
  const onChoose = vi.fn();
  render(picker("MdSavings", () => {}, onChoose));
  fireEvent.click(screen.getByRole("radio", { name: "Wallet" }), {
    detail: 1,
  });
  expect(onChoose).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("radio", { name: "Savings" }));
  expect(onChoose).toHaveBeenCalledTimes(1);
});
