// @vitest-environment happy-dom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Columns } from "./Columns";

afterEach(cleanup);

test("it renders each child", () => {
  render(
    <Columns>
      <p>First</p>
      <p>Second</p>
    </Columns>,
  );
  expect(screen.getByText("First")).toBeTruthy();
  expect(screen.getByText("Second")).toBeTruthy();
});
