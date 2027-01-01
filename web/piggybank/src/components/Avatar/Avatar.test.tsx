// @vitest-environment happy-dom
import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { avatarIcons, iconPaths } from "#internal/avatar-icons";
import { Avatar, avatarOf } from "./Avatar";

afterEach(cleanup);

test("a name's avatar is hidden and shows its initials", () => {
  const { container } = render(<Avatar name="Erste Bank" />);
  const avatar = container.firstElementChild as HTMLElement;
  expect(avatar.getAttribute("aria-hidden")).toBe("true");
  expect(avatar.textContent).toBe("EB");
});

test("the same name gives the same colour", () => {
  const one = avatarOf("Erste Bank").colour;
  const two = avatarOf("Erste Bank").colour;
  expect(one).toContain("oklch");
  expect(two).toBe(one);
});

test("an icon avatar is hidden and draws that icon's paths", () => {
  const { container } = render(<Avatar icon="MdWallet" />);
  const avatar = container.firstElementChild as HTMLElement;
  expect(avatar.getAttribute("aria-hidden")).toBe("true");
  expect(container.querySelectorAll("path").length).toBe(
    iconPaths.MdWallet.length,
  );
});

test("a medium avatar is marked medium", () => {
  const { container } = render(<Avatar icon="MdWallet" size="medium" />);
  const avatar = container.firstElementChild as HTMLElement;
  expect(avatar.dataset.size).toBe("medium");
});

test("a soft icon avatar is marked soft", () => {
  const { container } = render(<Avatar icon="MdWallet" tone="soft" />);
  const avatar = container.firstElementChild as HTMLElement;
  expect(avatar.dataset.tone).toBe("soft");
});

test("an icon avatar is solid by default", () => {
  const { container } = render(<Avatar icon="MdWallet" />);
  const avatar = container.firstElementChild as HTMLElement;
  expect(avatar.hasAttribute("data-tone")).toBe(false);
});

test("an empty avatar is a hidden placeholder", () => {
  const { container } = render(<Avatar empty />);
  const avatar = container.firstElementChild as HTMLElement;
  expect(avatar.getAttribute("aria-hidden")).toBe("true");
  expect(avatar.dataset.kind).toBe("empty");
  expect(avatar.textContent).toBe("");
});

test("the portfolio icon names start with MdWallet and number 86", () => {
  expect(avatarIcons).toHaveLength(86);
  expect(avatarIcons[0]).toBe("MdWallet");
});
