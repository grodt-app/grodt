// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { FileButton } from "./FileButton";

afterEach(cleanup);

test("its button is secondary unless given another variant", () => {
  const { unmount } = render(
    <FileButton label="Choose a file" onFile={() => {}} />,
  );
  expect(
    screen.getByRole("button", { name: "Choose a file" }).dataset.variant,
  ).toBe("secondary");
  unmount();
  render(
    <FileButton label="Choose a file" variant="primary" onFile={() => {}} />,
  );
  expect(
    screen.getByRole("button", { name: "Choose a file" }).dataset.variant,
  ).toBe("primary");
});

test("its hidden file input is named by its label and accepts the given types", () => {
  render(
    <FileButton
      label="Choose a file"
      accept=".csv,text/csv"
      onFile={() => {}}
    />,
  );
  const input = screen.getByLabelText("Choose a file");
  expect(input.getAttribute("type")).toBe("file");
  expect(input.getAttribute("accept")).toBe(".csv,text/csv");
});

test("onFile gets the chosen file's name and text", async () => {
  const onFile = vi.fn();
  render(<FileButton label="Choose a file" onFile={onFile} />);
  const file = new File(["Date,Type\n"], "trades.csv", {
    type: "text/csv",
  });
  fireEvent.change(screen.getByLabelText("Choose a file"), {
    target: { files: [file] },
  });
  await vi.waitFor(() =>
    expect(onFile).toHaveBeenCalledWith("trades.csv", "Date,Type\n"),
  );
});

test("choosing the same file twice calls onFile twice", async () => {
  const onFile = vi.fn();
  render(<FileButton label="Choose a file" onFile={onFile} />);
  const input = screen.getByLabelText("Choose a file");
  const file = new File(["a,b\n"], "trades.csv", { type: "text/csv" });
  fireEvent.change(input, { target: { files: [file] } });
  await vi.waitFor(() =>
    expect(onFile).toHaveBeenCalledWith("trades.csv", "a,b\n"),
  );
  expect((input as HTMLInputElement).value).toBe("");
  fireEvent.change(input, { target: { files: [file] } });
  await vi.waitFor(() => expect(onFile).toHaveBeenCalledTimes(2));
});

test("pressing the button opens the file input", () => {
  render(<FileButton label="Choose a file" onFile={() => {}} />);
  const input = screen.getByLabelText("Choose a file") as HTMLInputElement;
  const click = vi.spyOn(input, "click").mockImplementation(() => {});
  fireEvent.click(screen.getByRole("button", { name: "Choose a file" }));
  expect(click).toHaveBeenCalledTimes(1);
});
