// @vitest-environment happy-dom
import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { PageHeader } from "./PageHeader";

afterEach(cleanup);

test("its title is the page's first heading", () => {
  renderWithProvider(<PageHeader title="Portfolio" />);
  expect(
    screen.getByRole("heading", { level: 1, name: "Portfolio" }),
  ).toBeTruthy();
});

test("without a trail it has no back link", () => {
  renderWithProvider(<PageHeader title="Portfolio" />);
  expect(screen.queryByRole("link", { name: "Back" })).toBeNull();
});

test("without a trail the header is one row", () => {
  renderWithProvider(<PageHeader title="Portfolio" />);
  expect(screen.getByRole("banner").hasAttribute("data-layout")).toBe(false);
});

test("with a trail the header is stacked: the bar holds back and the menu, the title is under it", () => {
  renderWithProvider(
    <PageHeader
      title="Portfolio"
      trail={[
        { label: "Home", to: "/" },
        { label: "Portfolios", to: "/portfolio" },
      ]}
      menu={[{ label: "Archive", onSelect: () => {} }]}
    />,
  );
  const banner = screen.getByRole("banner");
  const back = screen.getByRole("link", { name: "Back to Portfolios" });
  const more = screen.getByRole("button", { name: "More" });
  const heading = screen.getByRole("heading", { level: 1 });
  expect(banner.getAttribute("data-layout")).toBe("stacked");
  expect(
    back.compareDocumentPosition(heading) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(
    more.compareDocumentPosition(heading) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

test("its line sits under the title", () => {
  renderWithProvider(<PageHeader title="Portfolio" line="EUR · Euro" />);
  const heading = screen.getByRole("heading", { level: 1 });
  const line = screen.getByText("EUR · Euro");
  expect(
    heading.compareDocumentPosition(line) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

test("its heading is the title only, after the avatar, with the chip after it", () => {
  renderWithProvider(
    <PageHeader
      title="Brokerage"
      avatar={<span>BR</span>}
      chip={<span>Not in net worth</span>}
    />,
  );
  const heading = screen.getByRole("heading", { level: 1 });
  expect(heading.textContent).toBe("Brokerage");
  expect(screen.getByRole("banner").textContent).toBe(
    "BRBrokerageNot in net worth",
  );
  expect(heading.nextElementSibling?.textContent).toBe("Not in net worth");
});

test("a hidden title keeps the level-1 heading and hides the rest", () => {
  renderWithProvider(
    <PageHeader
      title="Home"
      trail={[{ label: "Home", to: "/" }]}
      action={<span>Edit</span>}
      titleHidden
    />,
  );
  expect(screen.getByRole("heading", { level: 1, name: "Home" })).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Back to Home" })).toBeNull();
  expect(screen.queryByRole("banner")).toBeNull();
  expect(screen.queryByText("Edit")).toBeNull();
});

test("its menu opens on the more button and selects an item after closing", () => {
  const onSelect = vi.fn();
  renderWithProvider(
    <PageHeader title="Portfolio" menu={[{ label: "Archive", onSelect }]} />,
  );
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  fireEvent.click(screen.getByRole("button", { name: "Archive" }));
  expect(onSelect).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole("button", { name: "Archive" })).toBeNull();
});

const trail = [
  { label: "Home", to: "/" },
  { label: "Erste", to: "/brokerages/b1" },
  { label: "Main", to: "/accounts/a1" },
];

function stubIntersectionObserver() {
  const callbacks = new Map<Element, IntersectionObserverCallback>();
  const instances: {
    observed: Element[];
    disconnectCalls: number;
  }[] = [];
  class FakeIntersectionObserver {
    callback: IntersectionObserverCallback;
    observed: Element[] = [];
    disconnectCalls = 0;
    constructor(callback: IntersectionObserverCallback) {
      this.callback = callback;
      instances.push(this);
    }
    observe(element: Element) {
      this.observed.push(element);
      callbacks.set(element, this.callback);
    }
    disconnect() {
      this.disconnectCalls += 1;
    }
    unobserve() {}
    takeRecords() {
      return [];
    }
  }
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
  return { callbacks, instances };
}

test("with a trail its breadcrumb lists each crumb as a link, in order", () => {
  renderWithProvider(<PageHeader title="Main" trail={trail} />);
  const navigation = screen.getByRole("navigation", { name: "Breadcrumb" });
  const links = within(navigation).getAllByRole("link");
  expect(links.map((link) => link.textContent)).toEqual([
    "Home",
    "Erste",
    "Main",
  ]);
  expect(links.map((link) => link.getAttribute("href"))).toEqual([
    "/",
    "/brokerages/b1",
    "/accounts/a1",
  ]);
});

test("a trail of one shows a chevron before its parent", () => {
  renderWithProvider(
    <PageHeader
      title="Region and currency"
      trail={[{ label: "Settings", to: "/settings" }]}
    />,
  );
  const navigation = screen.getByRole("navigation", { name: "Breadcrumb" });
  const link = within(navigation).getByRole("link", { name: "Settings" });
  expect(link.querySelector("svg")).not.toBeNull();
});

test("a trail of one onPress crumb shows a chevron before it", () => {
  renderWithProvider(
    <PageHeader
      title="Region and currency"
      trail={[{ label: "Settings", onPress: () => {} }]}
    />,
  );
  const navigation = screen.getByRole("navigation", { name: "Breadcrumb" });
  const button = within(navigation).getByRole("button", { name: "Settings" });
  expect(button.querySelector("svg")).not.toBeNull();
});

test("a longer trail has no chevron", () => {
  renderWithProvider(<PageHeader title="Main" trail={trail} />);
  const navigation = screen.getByRole("navigation", { name: "Breadcrumb" });
  expect(navigation.querySelector("svg")).toBeNull();
});

test("a crumb with onPress is a button that calls it", () => {
  const onPress = vi.fn();
  renderWithProvider(
    <PageHeader title="Main" trail={[{ label: "Detail", onPress }]} />,
  );
  const navigation = screen.getByRole("navigation", { name: "Breadcrumb" });
  const button = within(navigation).getByRole("button", { name: "Detail" });
  fireEvent.click(button);
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("the phone Back of an onPress parent is a button named for it that calls it", () => {
  const onPress = vi.fn();
  renderWithProvider(
    <PageHeader title="Main" trail={[{ label: "Detail", onPress }]} />,
  );
  const back = screen.getByRole("button", { name: "Back to Detail" });
  fireEvent.click(back);
  expect(onPress).toHaveBeenCalledTimes(1);
});

test("with a trail its back link is named for the parent and goes there", () => {
  renderWithProvider(<PageHeader title="Main" trail={trail} />);
  const back = screen.getByRole("link", { name: "Back to Main" });
  expect(back.getAttribute("href")).toBe("/accounts/a1");
  expect(back.textContent).toBe("Main");
});

test("with a trail the title is the page's heading and the bar's copy is hidden", () => {
  renderWithProvider(<PageHeader title="Main" trail={trail} />);
  expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  expect(screen.getByRole("heading", { level: 1, name: "Main" })).toBeTruthy();
  const barCopy = [
    ...screen.getByRole("banner").querySelectorAll('[aria-hidden="true"]'),
  ].find((element) => element.textContent === "Main");
  expect(barCopy).toBeDefined();
});

test("with a trail the menu is in the bar", () => {
  renderWithProvider(
    <PageHeader
      title="Main"
      trail={trail}
      menu={[{ label: "Archive", onSelect: () => {} }]}
    />,
  );
  const banner = screen.getByRole("banner");
  const more = screen.getByRole("button", { name: "More" });
  const heading = screen.getByRole("heading", { level: 1 });
  expect(banner.getAttribute("data-layout")).toBe("stacked");
  expect(
    more.compareDocumentPosition(heading) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

test("the bar is marked once the page scrolls and the title has left", () => {
  const { callbacks } = stubIntersectionObserver();
  try {
    renderWithProvider(<PageHeader title="Main" trail={trail} />);
    const banner = screen.getByRole("banner");
    const sentinel = banner.firstElementChild as Element;
    const heading = screen.getByRole("heading", { level: 1 });
    const titleWrapper = heading.parentElement as Element;
    const bar = screen.getByRole("link", { name: "Back to Main" })
      .parentElement as HTMLElement;
    const sentinelCallback = callbacks.get(sentinel);
    const titleCallback = callbacks.get(titleWrapper);
    expect(sentinelCallback).toBeDefined();
    expect(titleCallback).toBeDefined();

    sentinelCallback?.(
      [
        {
          isIntersecting: false,
          boundingClientRect: { top: -10 },
        } as IntersectionObserverEntry,
      ],
      {} as IntersectionObserver,
    );
    expect(bar.hasAttribute("data-scrolled")).toBe(true);
    sentinelCallback?.(
      [
        {
          isIntersecting: true,
          boundingClientRect: { top: 0 },
        } as IntersectionObserverEntry,
      ],
      {} as IntersectionObserver,
    );
    expect(bar.hasAttribute("data-scrolled")).toBe(false);

    titleCallback?.(
      [
        {
          isIntersecting: false,
          boundingClientRect: { top: -10 },
        } as IntersectionObserverEntry,
      ],
      {} as IntersectionObserver,
    );
    expect(bar.hasAttribute("data-title-in-bar")).toBe(true);
    titleCallback?.(
      [
        {
          isIntersecting: true,
          boundingClientRect: { top: 100 },
        } as IntersectionObserverEntry,
      ],
      {} as IntersectionObserver,
    );
    expect(bar.hasAttribute("data-title-in-bar")).toBe(false);

    titleCallback?.(
      [
        {
          isIntersecting: false,
          boundingClientRect: { top: 900 },
        } as IntersectionObserverEntry,
      ],
      {} as IntersectionObserver,
    );
    expect(bar.hasAttribute("data-title-in-bar")).toBe(false);
  } finally {
    vi.unstubAllGlobals();
  }
});

test("without IntersectionObserver it still renders", () => {
  vi.stubGlobal("IntersectionObserver", undefined);
  try {
    renderWithProvider(<PageHeader title="Main" trail={trail} />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Main" }),
    ).toBeTruthy();
  } finally {
    vi.unstubAllGlobals();
  }
});

test("unmounting disconnects its observers", () => {
  const { instances } = stubIntersectionObserver();
  try {
    const { unmount } = renderWithProvider(
      <PageHeader title="Main" trail={trail} />,
    );
    expect(instances).toHaveLength(2);
    expect(instances.every((observer) => observer.disconnectCalls === 0)).toBe(
      true,
    );
    unmount();
    expect(instances.every((observer) => observer.disconnectCalls === 1)).toBe(
      true,
    );
  } finally {
    vi.unstubAllGlobals();
  }
});
