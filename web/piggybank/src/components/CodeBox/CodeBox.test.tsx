// @vitest-environment happy-dom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { CodeBox, type CodeBoxProps } from "./CodeBox";

afterEach(cleanup);

const props: CodeBoxProps = {
  label: "Emergency kit",
  text: "word one word two word three",
  copyLabel: "Copy",
  copiedLabel: "Copied",
  copyFailedLabel: "Copy failed",
};

const clipboard = (writeText: () => Promise<void>) => {
  Object.defineProperty(navigator, "clipboard", {
    configurable: true,
    value: { writeText },
  });
};

test("the box shows its name and its text", () => {
  render(<CodeBox {...props} />);
  const box = screen.getByLabelText("Emergency kit");
  expect(box.tagName).toBe("PRE");
  expect(box.textContent).toBe(props.text);
});

test("copy writes the text, says so and tells the caller", async () => {
  const writeText = vi.fn().mockResolvedValue(undefined);
  clipboard(writeText);
  const onCopied = vi.fn();
  render(<CodeBox {...props} onCopied={onCopied} />);
  fireEvent.click(screen.getByRole("button", { name: "Copy" }));
  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toBe("Copied"),
  );
  expect(writeText).toHaveBeenCalledWith(props.text);
  expect(onCopied).toHaveBeenCalledTimes(1);
});

test("a refused clipboard falls back and says it failed", async () => {
  const writeText = vi.fn().mockRejectedValue(new Error("refused"));
  clipboard(writeText);
  const execCommand = vi.fn().mockReturnValue(false);
  Object.defineProperty(document, "execCommand", {
    configurable: true,
    value: execCommand,
  });
  render(<CodeBox {...props} />);
  fireEvent.click(screen.getByRole("button", { name: "Copy" }));
  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toBe("Copy failed"),
  );
  expect(execCommand).toHaveBeenCalledWith("copy");
});
