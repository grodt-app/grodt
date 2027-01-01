// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { AuthPage } from "./AuthPage";

afterEach(cleanup);

test("it shows the app's name over the title and children", () => {
  render(
    <AuthPage appName="Grodt" logoSrc="/icon.svg" title="Log in">
      <p>Email and password</p>
    </AuthPage>,
  );
  expect(screen.getByText("Grodt")).toBeTruthy();
  expect(
    screen.getByRole("heading", { level: 1, name: "Log in" }),
  ).toBeTruthy();
  expect(screen.getByText("Email and password")).toBeTruthy();
});
