// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { GroupRow, type GroupRowProps } from "./GroupRow";

afterEach(cleanup);

function ControlledGroupRow({
  initial = "x",
  next = "12",
}: {
  initial?: string;
  next?: string;
}) {
  const [value, setValue] = useState(initial);
  return (
    <>
      <button type="button" onClick={() => setValue(next)}>
        Replace
      </button>
      <GroupRow
        label="Price"
        input={{
          name: "price",
          value,
          onChange: setValue,
          pattern: "[0-9]+",
          formatMessage: "Enter digits only.",
        }}
      />
    </>
  );
}

test("a plain value row shows its label and its value", () => {
  render(<GroupRow label="Currency" value="CHF" />);
  expect(screen.getByText("Currency")).toBeTruthy();
  expect(screen.getByText("CHF")).toBeTruthy();
});

test("a link row navigates through the provider", () => {
  const navigate = vi.fn();
  renderWithProvider(<GroupRow label="Brokerages" to="/brokerages" />, {
    navigate,
  });
  const link = screen.getByRole("link", { name: "Brokerages" });
  expect(link.getAttribute("href")).toBe("/brokerages");
  const prevented = fireEvent.click(link) === false;
  expect(navigate).toHaveBeenCalledWith("/brokerages");
  expect(prevented).toBe(true);
});

test("a press row calls onPress", () => {
  const onPress = vi.fn();
  render(<GroupRow label="Export" onPress={onPress} />);
  fireEvent.click(screen.getByRole("button", { name: "Export" }));
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("a select row is the value, named by its label", () => {
  const onChange = vi.fn();
  render(
    <GroupRow
      label="Currency"
      select={{
        name: "currency",
        value: "chf",
        options: [
          ["chf", "CHF"],
          ["eur", "EUR"],
        ],
        onChange,
      }}
    />,
  );
  const select = screen.getByRole("combobox", { name: "Currency" });
  fireEvent.change(select, { target: { value: "eur" } });
  expect(onChange).toHaveBeenCalledWith("eur");
});

test("a pointer press marks the select, cleared by a key press or leaving", () => {
  render(
    <GroupRow
      label="Currency"
      select={{
        name: "currency",
        value: "chf",
        options: [
          ["chf", "CHF"],
          ["eur", "EUR"],
        ],
        onChange: () => {},
      }}
    />,
  );
  const select = screen.getByRole("combobox", { name: "Currency" });
  fireEvent.pointerDown(select);
  expect(select.hasAttribute("data-pointer")).toBe(true);
  fireEvent.keyDown(select, { key: "ArrowDown" });
  expect(select.hasAttribute("data-pointer")).toBe(false);
  fireEvent.pointerDown(select);
  expect(select.hasAttribute("data-pointer")).toBe(true);
  fireEvent.blur(select);
  expect(select.hasAttribute("data-pointer")).toBe(false);
});

test("a select pressed without focus loses its mark by pointerup, pointercancel or Tab's keyup", () => {
  render(
    <GroupRow
      label="Currency"
      select={{
        name: "currency",
        value: "chf",
        options: [
          ["chf", "CHF"],
          ["eur", "EUR"],
        ],
        onChange: () => {},
      }}
    />,
  );
  const select = screen.getByRole("combobox", { name: "Currency" });
  fireEvent.pointerDown(select);
  fireEvent.pointerUp(select);
  expect(select.hasAttribute("data-pointer")).toBe(false);
  fireEvent.pointerDown(select);
  fireEvent.pointerCancel(select);
  expect(select.hasAttribute("data-pointer")).toBe(false);
  fireEvent.pointerDown(select);
  fireEvent.focus(select);
  fireEvent.keyUp(select, { key: "Tab" });
  expect(select.hasAttribute("data-pointer")).toBe(false);
});

test("a select press that focuses keeps its mark until a key or blur", () => {
  render(
    <GroupRow
      label="Currency"
      select={{
        name: "currency",
        value: "chf",
        options: [
          ["chf", "CHF"],
          ["eur", "EUR"],
        ],
        onChange: () => {},
      }}
    />,
  );
  const select = screen.getByRole("combobox", { name: "Currency" });
  select.focus();
  fireEvent.pointerDown(select);
  fireEvent.pointerUp(select);
  expect(select.hasAttribute("data-pointer")).toBe(true);
  fireEvent.keyUp(select, { key: "ArrowDown" });
  expect(select.hasAttribute("data-pointer")).toBe(false);
  select.focus();
  fireEvent.pointerDown(select);
  fireEvent.pointerUp(select);
  expect(select.hasAttribute("data-pointer")).toBe(true);
  fireEvent.blur(select);
  expect(select.hasAttribute("data-pointer")).toBe(false);
});

test("a required select row is required, and an error marks it invalid", () => {
  render(
    <GroupRow
      label="Currency"
      select={{
        name: "currency",
        value: "",
        options: [
          ["", "Choose a currency"],
          ["chf", "CHF"],
        ],
        onChange: () => {},
        required: true,
      }}
      error="Choose a currency from the list."
    />,
  );
  const select = screen.getByRole("combobox", {
    name: "Currency",
  }) as HTMLSelectElement;
  expect(select.required).toBe(true);
  expect(select.getAttribute("aria-invalid")).toBe("true");
});

test("an input row is end-aligned and named by its label", () => {
  const onChange = vi.fn();
  render(
    <GroupRow
      label="Location"
      input={{ name: "location", value: "Zurich", onChange }}
    />,
  );
  const input = screen.getByRole("textbox", { name: "Location" });
  fireEvent.change(input, { target: { value: "Basel" } });
  expect(onChange).toHaveBeenCalledWith("Basel");
});

test("an input row can name a unit, its input mode and its pattern", () => {
  const onChange = vi.fn();
  render(
    <GroupRow
      label="Price"
      input={{
        name: "price",
        value: "12.50",
        onChange,
        inputMode: "decimal",
        pattern: "[0-9]+([.][0-9]{1,8})?",
        unit: "EUR",
      }}
    />,
  );
  const input = screen.getByRole("textbox", {
    name: "Price",
  }) as HTMLInputElement;
  expect(input.inputMode).toBe("decimal");
  expect(input.getAttribute("pattern")).toBe("[0-9]+([.][0-9]{1,8})?");
  expect(screen.getByText("EUR")).toBeTruthy();
});

test("a refused input format shows the caller's message once left and clears on input", () => {
  const { rerender } = render(
    <GroupRow
      label="Price"
      input={{
        name: "price",
        value: "x",
        onChange: () => {},
        pattern: "[0-9]+",
        formatMessage: "Enter digits only.",
      }}
    />,
  );
  const input = screen.getByRole("textbox", { name: "Price" });
  fireEvent.blur(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Enter digits only.")).toBeTruthy();
  rerender(
    <GroupRow
      label="Price"
      input={{
        name: "price",
        value: "12",
        onChange: () => {},
        pattern: "[0-9]+",
        formatMessage: "Enter digits only.",
      }}
    />,
  );
  fireEvent.input(input);
  expect(input.getAttribute("aria-invalid")).toBeNull();
  expect(screen.queryByText("Enter digits only.")).toBeNull();
});

test("a refused controlled input's message clears when the parent replaces it with a valid one", () => {
  render(<ControlledGroupRow />);
  const input = screen.getByRole("textbox", {
    name: "Price",
  }) as HTMLInputElement;
  fireEvent.blur(input);
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(screen.getByText("Enter digits only.")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Replace" }));
  expect(screen.queryByText("Enter digits only.")).toBeNull();
  expect(input.getAttribute("aria-invalid")).toBeNull();
  expect(input.validity.valid).toBe(true);
});

test("an error wins over a refused input format", () => {
  render(
    <GroupRow
      label="Price"
      input={{
        name: "price",
        value: "x",
        onChange: () => {},
        pattern: "[0-9]+",
        formatMessage: "Enter digits only.",
      }}
      error="Enter a price."
    />,
  );
  const input = screen.getByRole("textbox", { name: "Price" });
  fireEvent.blur(input);
  expect(screen.getByText("Enter a price.")).toBeTruthy();
  expect(screen.queryByText("Enter digits only.")).toBeNull();
});

test("a toggle row ends in its switch, named by its label", () => {
  const onChange = vi.fn();
  render(
    <GroupRow
      label="Count in net worth"
      toggle={{ checked: false, onChange }}
    />,
  );
  const control = screen.getByRole("switch", {
    name: "Count in net worth",
  }) as HTMLInputElement;
  fireEvent.click(control);
  expect(onChange).toHaveBeenCalledWith(true);
});

test("a named toggle row takes part in its form's data", () => {
  render(
    <form aria-label="Settings">
      <GroupRow
        label="Store backups here"
        toggle={{ name: "on", checked: true, onChange: () => {} }}
      />
    </form>,
  );
  const form = screen.getByRole("form", {
    name: "Settings",
  }) as HTMLFormElement;
  expect(new FormData(form).get("on")).toBe("on");
});

test("a tick row is a radio, ticked when selected", () => {
  const onSelect = vi.fn();
  const { unmount } = render(
    <GroupRow label="Daily" tick={{ selected: true, onSelect }} />,
  );
  const checked = screen.getByRole("radio", {
    name: "Daily",
  }) as HTMLInputElement;
  expect(checked.checked).toBe(true);
  unmount();
  render(<GroupRow label="Daily" tick={{ selected: false, onSelect }} />);
  fireEvent.click(screen.getByRole("radio", { name: "Daily" }));
  expect(onSelect).toHaveBeenCalledTimes(1);
});

test("an error shows under the row", () => {
  render(<GroupRow label="Currency" value="CHF" error="The rate is stale." />);
  expect(screen.getByText("The rate is stale.")).toBeTruthy();
});

test("a tick row named for a form takes part in its form's data", () => {
  render(
    <form aria-label="Settlement">
      <GroupRow
        label="Cash"
        tick={{
          name: "settlement",
          value: "cash",
          selected: true,
          onSelect: () => {},
        }}
      />
    </form>,
  );
  const form = screen.getByRole("form", {
    name: "Settlement",
  }) as HTMLFormElement;
  expect(new FormData(form).get("settlement")).toBe("cash");
});

test("an error is the row's description", () => {
  render(
    <GroupRow
      label="Account"
      select={{
        name: "accountId",
        value: "one",
        options: [["one", "One"]],
        onChange: () => {},
      }}
      error="Choose another account."
    />,
  );
  const select = screen.getByRole("combobox", { name: "Account" });
  const description = document.getElementById(
    select.getAttribute("aria-describedby") ?? "",
  );
  expect(description?.textContent).toBe("Choose another account.");
});

test("an input row can cap its length", () => {
  render(
    <GroupRow
      label="Note"
      input={{ name: "note", value: "", onChange: () => {}, maxLength: 500 }}
    />,
  );
  const input = screen.getByRole("textbox", {
    name: "Note",
  }) as HTMLInputElement;
  expect(input.maxLength).toBe(500);
});

test("an input row marks itself invalid and describes its hint and error", () => {
  render(
    <GroupRow
      label="Location"
      hint="Where the backups go."
      input={{ name: "location", value: "", onChange: () => {} }}
      error="Choose a folder."
    />,
  );
  const input = screen.getByRole("textbox", { name: "Location" });
  expect(input.getAttribute("aria-invalid")).toBe("true");
  const described = (input.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id)?.textContent);
  expect(described).toEqual(["Where the backups go.", "Choose a folder."]);
});

test("a toggle row marks itself invalid and describes its hint and error", () => {
  render(
    <GroupRow
      label="Store backups here"
      hint="Needs a passphrase first."
      toggle={{ checked: false, onChange: () => {} }}
      error="Choose a location."
    />,
  );
  const control = screen.getByRole("switch", { name: "Store backups here" });
  expect(control.getAttribute("aria-invalid")).toBe("true");
  const described = (control.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id)?.textContent);
  expect(described).toEqual([
    "Needs a passphrase first.",
    "Choose a location.",
  ]);
});

test("a row cannot be a link and a toggle at once", () => {
  const toggle = { checked: false, onChange: () => {} };
  const both = { label: "One", to: "/one", toggle };
  // @ts-expect-error a row ends in one control, never two
  const row: GroupRowProps = both;
  expect(row.label).toBe("One");
});
