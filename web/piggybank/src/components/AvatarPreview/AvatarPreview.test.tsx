// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { AvatarPreview } from "./AvatarPreview";

afterEach(cleanup);

test("shows the name as typed", () => {
  render(
    <AvatarPreview
      avatar={<span />}
      name="Erste Bank"
      placeholder="New portfolio"
    />,
  );
  const name = screen.getByText("Erste Bank");
  expect(name.dataset.placeholder).toBe("false");
});

test("shows the placeholder while the name is empty, and marks it", () => {
  render(
    <AvatarPreview avatar={<span />} name="  " placeholder="New portfolio" />,
  );
  const name = screen.getByText("New portfolio");
  expect(name.dataset.placeholder).toBe("true");
});
