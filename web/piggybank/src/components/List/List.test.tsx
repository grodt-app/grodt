// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { List, type ListItem } from "./List";

afterEach(cleanup);

test("a link row is an anchor that navigates through the provider", () => {
  const navigate = vi.fn();
  renderWithProvider(
    <List items={[{ id: "one", title: "Brokerage", to: "/brokerage" }]} />,
    { navigate },
  );
  const link = screen.getByRole("link", { name: "Brokerage" });
  expect(link.getAttribute("href")).toBe("/brokerage");
  const prevented = fireEvent.click(link) === false;
  expect(navigate).toHaveBeenCalledWith("/brokerage");
  expect(prevented).toBe(true);
});

test("a press row is a button that calls onPress", () => {
  const onPress = vi.fn();
  renderWithProvider(
    <List items={[{ id: "one", title: "Refresh", onPress }]} />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("a labelled press row is named by its label alone", () => {
  const onPress = vi.fn();
  renderWithProvider(
    <List
      items={[
        {
          id: "one",
          title: "VWCE · XETR",
          detail: "EUR · You hold 2",
          label: "Choose VWCE · XETR · EUR",
          onPress,
        },
      ]}
    />,
  );
  fireEvent.click(
    screen.getByRole("button", { name: "Choose VWCE · XETR · EUR" }),
  );
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("a disabled press row is disabled and does not press", () => {
  const onPress = vi.fn();
  renderWithProvider(
    <List items={[{ id: "one", title: "Refresh", onPress, disabled: true }]} />,
  );
  const row = screen.getByRole("button", {
    name: "Refresh",
  }) as HTMLButtonElement;
  expect(row.disabled).toBe(true);
  fireEvent.click(row);
  expect(onPress).not.toHaveBeenCalled();
});

test("an action row ends in its secondary button, with its accessible label", () => {
  const onPress = vi.fn();
  renderWithProvider(
    <List
      items={[
        {
          id: "one",
          title: "Backups",
          action: {
            label: "Back up",
            onPress,
            accessibleLabel: "Back up now",
          },
        },
      ]}
    />,
  );
  const button = screen.getByRole("button", { name: "Back up now" });
  expect(button.textContent).toBe("Back up");
  fireEvent.click(button);
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("a row can carry extra actions after its own", () => {
  renderWithProvider(
    <List
      items={[
        {
          id: "one",
          title: "First Market",
          actions: (
            <>
              <button type="button">Move up</button>
              <button type="button">Move down</button>
            </>
          ),
        },
      ]}
    />,
  );
  expect(screen.getByRole("button", { name: "Move up" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Move down" })).toBeTruthy();
});

test("link and press rows end in a chevron, other rows do not", () => {
  const { container } = renderWithProvider(
    <List
      items={[
        { id: "link", title: "Link", to: "/one" },
        { id: "press", title: "Press", onPress: () => {} },
        { id: "plain", title: "Plain" },
      ]}
    />,
  );
  expect(container.querySelectorAll("svg")).toHaveLength(2);
});

test("without seeAll every row shows", () => {
  const items: ListItem[] = Array.from({ length: 6 }, (_, index) => ({
    id: `row-${index}`,
    title: `Row ${index + 1}`,
  }));
  renderWithProvider(<List items={items} />);
  for (let row = 1; row <= 6; row++) {
    expect(screen.getByText(`Row ${row}`)).toBeTruthy();
  }
  expect(screen.queryByRole("link", { name: "See all" })).toBeNull();
  expect(screen.queryByRole("button", { name: "See all" })).toBeNull();
});

test("with seeAll the first cap rows show and a See all link follows", () => {
  const navigate = vi.fn();
  const items: ListItem[] = Array.from({ length: 6 }, (_, index) => ({
    id: `row-${index}`,
    title: `Row ${index + 1}`,
  }));
  renderWithProvider(
    <List items={items} cap={5} seeAll="/transactions?accountId=1" />,
    { navigate },
  );
  expect(screen.queryByText("Row 6")).toBeNull();
  const link = screen.getByRole("link", { name: "See all" });
  expect(link.getAttribute("href")).toBe("/transactions?accountId=1");
  const prevented = fireEvent.click(link) === false;
  expect(navigate).toHaveBeenCalledWith("/transactions?accountId=1");
  expect(prevented).toBe(true);
});

test("the See all link shows even with fewer rows than the cap", () => {
  renderWithProvider(
    <List
      items={[
        { id: "row-1", title: "Row 1" },
        { id: "row-2", title: "Row 2" },
      ]}
      cap={5}
      seeAll="/transactions"
    />,
  );
  expect(screen.getByRole("link", { name: "See all" })).toBeTruthy();
});

test("tail rows follow the rows", () => {
  renderWithProvider(
    <List
      items={[
        { id: "a", title: "A" },
        { id: "b", title: "B" },
      ]}
      tail={[{ id: "c", title: "C" }]}
    />,
  );
  const rows = screen.getAllByRole("listitem");
  expect(rows.map((row) => row.textContent)).toEqual(["A", "B", "C"]);
});

test("tail rows stay after a cap, before See all", () => {
  renderWithProvider(
    <List
      items={[
        { id: "a", title: "A" },
        { id: "b", title: "B" },
        { id: "c", title: "C" },
      ]}
      cap={2}
      seeAll="/transactions"
      tail={[{ id: "d", title: "D" }]}
    />,
  );
  const rows = screen.getAllByRole("listitem");
  expect(rows.map((row) => row.textContent)).toEqual(["A", "B", "D"]);
  const seeAll = screen.getByRole("link", { name: "See all" });
  expect(
    rows[rows.length - 1].compareDocumentPosition(seeAll) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

test("an error shows under the row", () => {
  renderWithProvider(
    <List
      items={[
        { id: "one", title: "Erste Bank", error: "The last sync failed." },
      ]}
    />,
  );
  expect(screen.getByText("The last sync failed.")).toBeTruthy();
});

test("a wrap row marks itself wrapped and keeps its long value whole", () => {
  const value =
    "A note long enough that the row has to wrap it onto more than one line.";
  renderWithProvider(
    <List items={[{ id: "one", title: "Note", value, wrap: true }]} />,
  );
  const shown = screen.getByText(value);
  expect(shown.textContent).toBe(value);
  expect(shown.closest("[data-wrap]")?.getAttribute("data-wrap")).toBe("true");
});

test("a muted row marks its title muted", () => {
  renderWithProvider(
    <List
      items={[{ id: "one", title: "Partial: no value yet.", muted: true }]}
    />,
  );
  const title = screen.getByText("Partial: no value yet.");
  expect(title.closest("[data-muted]")?.getAttribute("data-muted")).toBe(
    "true",
  );
});

describe("when the rows change order", () => {
  const rowHeight = 72;
  const items = (...ids: string[]): ListItem[] =>
    ids.map((id) => ({ id, title: id }));
  let animate: ReturnType<typeof vi.fn>;
  let laidOut: boolean;
  const ownAnimate = HTMLElement.prototype.animate;
  // The motion tokens, set on every element: happy-dom does not inherit custom properties.
  const tokens = (slide: string, lift = "280ms") => {
    for (const style of document.head.querySelectorAll("style")) style.remove();
    const style = document.createElement("style");
    style.textContent = `* { --pb-motion-duration-slide: ${slide}; --pb-motion-duration-lift: ${lift}; }`;
    document.head.append(style);
  };
  beforeEach(() => {
    laidOut = true;
    // happy-dom lays nothing out and has no Web Animations: a row's top is its place in the list, the list at 0.
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(
      function (this: Element) {
        const siblings = [...(this.parentElement?.children ?? [])];
        const top =
          laidOut && this.tagName === "LI"
            ? siblings.indexOf(this) * rowHeight
            : 0;
        return DOMRect.fromRect({ y: top, height: rowHeight });
      },
    );
    // Nor offsetParent, which is null while a row is not laid out.
    Object.defineProperty(HTMLElement.prototype, "offsetParent", {
      configurable: true,
      get(this: HTMLElement) {
        return laidOut ? this.parentElement : null;
      },
    });
    animate = vi.fn(() => ({ cancel: vi.fn() }));
    HTMLElement.prototype.animate = animate as never;
    tokens("240ms");
  });
  afterEach(() => {
    vi.restoreAllMocks();
    HTMLElement.prototype.animate = ownAnimate;
    Reflect.deleteProperty(HTMLElement.prototype, "offsetParent");
    for (const style of document.head.querySelectorAll("style")) style.remove();
  });
  const calls = () =>
    animate.mock.calls.map(([frames, options], i) => ({
      title: (animate.mock.contexts[i] as HTMLElement).textContent,
      from: frames[0].transform,
      duration: options.duration,
    }));

  test("each moved row slides from where it was, and the lifted one rises", () => {
    const { rerender } = renderWithProvider(<List items={items("a", "b")} />);
    expect(animate).not.toHaveBeenCalled();
    rerender(<List items={items("b", "a")} lifted="a" />);
    expect(calls()).toEqual([
      { title: "b", from: "translateY(72px)", duration: 240 },
      { title: "a", from: "translateY(-72px) scale(1)", duration: 280 },
    ]);
    const frames = animate.mock.calls[1][0] as Record<string, unknown>[];
    expect(frames).toHaveLength(3);
    expect(frames[1]).toMatchObject({
      offset: 0.5,
      transform: "translateY(-36px) scale(1.03)",
      boxShadow: "var(--pb-shadow-menu)",
    });
    for (const frame of frames) {
      expect(frame).toMatchObject({
        position: "relative",
        zIndex: 1,
        background: "var(--pb-color-raised)",
      });
    }
    for (const [, options] of animate.mock.calls) {
      expect(options).toMatchObject({ easing: "ease" });
    }
  });

  test("rows not laid out at first, as in a sheet that opens with them, are measured on the next frame", async () => {
    laidOut = false;
    const { rerender } = renderWithProvider(
      <List items={items("a", "b", "c")} />,
    );
    laidOut = true;
    await new Promise((done) => requestAnimationFrame(done));
    rerender(<List items={items("b", "a", "c")} lifted="a" />);
    expect(calls().map((c) => c.title)).toEqual(["b", "a"]);
  });

  test("nothing moves when the motion tokens are 0, as under reduced motion", () => {
    tokens("0ms", "0ms");
    const { rerender } = renderWithProvider(<List items={items("a", "b")} />);
    rerender(<List items={items("b", "a")} lifted="a" />);
    expect(animate).not.toHaveBeenCalled();
  });

  test("a slide still running when the order changes again is cancelled before measuring", () => {
    const { rerender } = renderWithProvider(
      <List items={items("a", "b", "c")} />,
    );
    rerender(<List items={items("b", "a", "c")} lifted="a" />);
    expect(animate).toHaveBeenCalledTimes(2);
    const started = animate.mock.results
      .slice(0, 2)
      .map((r) => r.value as { cancel: ReturnType<typeof vi.fn> });
    rerender(<List items={items("b", "c", "a")} lifted="a" />);
    for (const animation of started)
      expect(animation.cancel).toHaveBeenCalledTimes(1);
    expect(
      calls()
        .slice(2)
        .map((c) => c.title),
    ).toEqual(["c", "a"]);
  });

  test("an unmounted list cancels its slides", () => {
    const { rerender, unmount } = renderWithProvider(
      <List items={items("a", "b")} />,
    );
    rerender(<List items={items("b", "a")} />);
    const started = animate.mock.results.map(
      (r) => r.value as { cancel: ReturnType<typeof vi.fn> },
    );
    unmount();
    for (const animation of started)
      expect(animation.cancel).toHaveBeenCalledTimes(1);
  });
});
