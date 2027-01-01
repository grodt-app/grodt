// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { Button } from "./Button";

afterEach(cleanup);

test("each variant marks its root", () => {
  const variants = [
    "primary",
    "action",
    "secondary",
    "danger",
    "text",
  ] as const;
  render(
    <>
      {variants.map((variant) => (
        <Button key={variant} variant={variant}>
          {variant}
        </Button>
      ))}
    </>,
  );
  for (const variant of variants) {
    expect(screen.getByRole("button", { name: variant }).dataset.variant).toBe(
      variant,
    );
  }
});

test("wide marks its root, false unless given", () => {
  const { unmount } = render(<Button>Save</Button>);
  expect(screen.getByRole("button", { name: "Save" }).dataset.wide).toBe(
    "false",
  );
  unmount();
  render(<Button wide>Save</Button>);
  expect(screen.getByRole("button", { name: "Save" }).dataset.wide).toBe(
    "true",
  );
});

test("a submit button submits its form", () => {
  render(<Button type="submit">Save</Button>);
  expect(
    screen.getByRole("button", { name: "Save" }).getAttribute("type"),
  ).toBe("submit");
});

test("disabled disables the button", () => {
  render(<Button disabled>Save</Button>);
  const button = screen.getByRole("button", {
    name: "Save",
  }) as HTMLButtonElement;
  expect(button.disabled).toBe(true);
});

test("pending disables the button and marks it busy", () => {
  render(<Button pending>Save</Button>);
  const button = screen.getByRole("button", {
    name: "Save",
  }) as HTMLButtonElement;
  expect(button.disabled).toBe(true);
  expect(button.getAttribute("aria-busy")).toBe("true");
});

test("onPress runs on a click, and not while disabled", () => {
  const onPress = vi.fn();
  const { unmount } = render(<Button onPress={onPress}>Save</Button>);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(onPress).toHaveBeenCalledTimes(1);
  unmount();
  render(
    <Button disabled onPress={onPress}>
      Save
    </Button>,
  );
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("label and describedBy set their aria attributes", () => {
  render(
    <Button label="Test Backblaze B2" describedBy="backblaze-hint">
      Test
    </Button>,
  );
  const button = screen.getByRole("button", { name: "Test Backblaze B2" });
  expect(button.getAttribute("aria-describedby")).toBe("backblaze-hint");
});

test("with a destination it is a link that navigates through the provider", () => {
  const navigate = vi.fn();
  renderWithProvider(<Button to="/settings">Settings</Button>, { navigate });
  const link = screen.getByRole("link", { name: "Settings" });
  expect(link.getAttribute("href")).toBe("/settings");
  const prevented = fireEvent.click(link) === false;
  expect(navigate).toHaveBeenCalledWith("/settings");
  expect(prevented).toBe(true);
});
