// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { createRef, type Ref, useState } from "react";
import { afterEach, beforeAll, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { Button } from "../Button/Button";
import { TextField } from "../TextField/TextField";
import { Sheet, SheetPage } from "./Sheet";

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.removeAttribute("open");
  };
});

afterEach(cleanup);

function sheet(onClose: () => void = () => {}) {
  return renderWithProvider(
    <Sheet title="Delete account" open onClose={onClose}>
      <p>It will be gone.</p>
    </Sheet>,
  );
}

test("open renders the title and the children", () => {
  sheet();
  expect(screen.getByRole("heading", { name: "Delete account" })).toBeTruthy();
  expect(screen.getByText("It will be gone.")).toBeTruthy();
});

test("the close button calls onClose", () => {
  const onClose = vi.fn();
  sheet(onClose);
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  expect(onClose).toHaveBeenCalledTimes(1);
});

test("with onBack it shows a back button", () => {
  renderWithProvider(
    <Sheet title="Pick an icon" open onClose={() => {}} onBack={() => {}}>
      <p>Icons</p>
    </Sheet>,
  );
  expect(screen.getByRole("button", { name: "Back" })).toBeTruthy();
});

test("a sheet page hands its element to the caller's ref", () => {
  const ref = createRef<HTMLDivElement>();
  renderWithProvider(
    <Sheet title="Pick an icon" open onClose={() => {}}>
      <SheetPage ref={ref}>
        <p>Icons</p>
      </SheetPage>
    </Sheet>,
  );
  expect(ref.current?.textContent).toBe("Icons");
});

test("a sheet whose body starts with a button focuses the dialog", () => {
  renderWithProvider(
    <Sheet title="Pick an icon" open onClose={() => {}}>
      <Button>Save</Button>
    </Sheet>,
  );
  expect(document.activeElement).toBe(screen.getByRole("dialog"));
});

test("a sheet whose body starts with a text field focuses it", () => {
  renderWithProvider(
    <Sheet title="Delete account" open onClose={() => {}}>
      <TextField name="name" label="Name" />
      <Button>Save</Button>
    </Sheet>,
  );
  expect(document.activeElement).toBe(screen.getByLabelText("Name"));
});

function SwappingPages({
  secondRef,
  field = false,
}: {
  secondRef?: Ref<HTMLDivElement>;
  field?: boolean;
} = {}) {
  const [second, setSecond] = useState(false);
  return (
    <Sheet title="Pick an icon" open onClose={() => {}}>
      {second ? (
        <SheetPage ref={secondRef} key="second">
          {field && <TextField name="amount" label="Amount" />}
          <Button>Second page</Button>
        </SheetPage>
      ) : (
        <SheetPage key="first">
          <Button onPress={() => setSecond(true)}>Second page</Button>
        </SheetPage>
      )}
    </Sheet>
  );
}

test("a page shown after the sheet opened focuses the page, not its first button", () => {
  const second = createRef<HTMLDivElement>();
  renderWithProvider(<SwappingPages secondRef={second} />);
  fireEvent.click(screen.getByRole("button", { name: "Second page" }));
  expect(document.activeElement).toBe(second.current);
});

test("a page shown after the sheet opened focuses its first text field", () => {
  renderWithProvider(<SwappingPages field />);
  fireEvent.click(screen.getByRole("button", { name: "Second page" }));
  expect(document.activeElement).toBe(screen.getByLabelText("Amount"));
});

function HiddenThenShown({ secondRef }: { secondRef: Ref<HTMLDivElement> }) {
  const [shown, setShown] = useState(false);
  return (
    <Sheet title="Pick an icon" open onClose={() => {}}>
      <SheetPage>
        <Button onPress={() => setShown(true)}>Show second</Button>
      </SheetPage>
      <SheetPage ref={secondRef} hidden={!shown}>
        <Button>Second choice</Button>
      </SheetPage>
    </Sheet>
  );
}

test("a hidden page that is shown takes the focus", () => {
  const second = createRef<HTMLDivElement>();
  renderWithProvider(<HiddenThenShown secondRef={second} />);
  fireEvent.click(screen.getByRole("button", { name: "Show second" }));
  expect(document.activeElement).toBe(second.current);
});

test("a hidden sheet page keeps its fields in the dialog but out of sight", () => {
  const ref = createRef<HTMLDivElement>();
  renderWithProvider(
    <Sheet title="Pick an icon" open onClose={() => {}}>
      <SheetPage ref={ref} hidden>
        <p>Icons</p>
      </SheetPage>
    </Sheet>,
  );
  expect(ref.current?.hidden).toBe(true);
  expect(ref.current?.textContent).toBe("Icons");
});

function SheetOverButton() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button onPress={() => setOpen(true)}>Open</Button>
      <Sheet title="Edit" open={open} onClose={() => setOpen(false)}>
        <p>Edit the thing.</p>
      </Sheet>
    </>
  );
}

test("closing a sheet after a pointer press gives focus back marked data-pointer", () => {
  renderWithProvider(<SheetOverButton />);
  const opener = screen.getByRole("button", { name: "Open" });
  opener.focus();
  fireEvent.click(opener);
  const close = screen.getByRole("button", { name: "Close" });
  fireEvent.pointerDown(close);
  fireEvent.click(close);
  expect(document.activeElement).toBe(opener);
  expect(opener.dataset.pointer).toBe("true");
});

test("closing a sheet with Escape gives focus back unmarked", () => {
  renderWithProvider(<SheetOverButton />);
  const opener = screen.getByRole("button", { name: "Open" });
  opener.focus();
  fireEvent.click(opener);
  const dialog = screen.getByRole("dialog");
  fireEvent.keyDown(document, { key: "Escape" });
  fireEvent(dialog, new Event("close"));
  expect(document.activeElement).toBe(opener);
  expect(opener.dataset.pointer).toBeUndefined();
});
