// @vitest-environment happy-dom
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { renderWithProvider } from "../../test-utils";
import { Link } from "./Link";

afterEach(cleanup);

test("points at the address it links to", () => {
  renderWithProvider(<Link to="/settings">Settings</Link>);
  expect(screen.getByRole("link").getAttribute("href")).toBe("/settings");
});

test("a plain click navigates without a page load", () => {
  const navigate = vi.fn();
  renderWithProvider(<Link to="/settings">Settings</Link>, { navigate });
  const prevented = fireEvent.click(screen.getByRole("link")) === false;
  expect(navigate).toHaveBeenCalledWith("/settings");
  expect(prevented).toBe(true);
});

test("an external link opens a new tab and a plain click is not prevented", () => {
  const navigate = vi.fn();
  renderWithProvider(
    <Link external to="https://example.com">
      Example
    </Link>,
    { navigate },
  );
  const link = screen.getByRole("link");
  expect(link.getAttribute("target")).toBe("_blank");
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  const prevented = fireEvent.click(link) === false;
  expect(prevented).toBe(false);
  expect(navigate).not.toHaveBeenCalled();
});

test("a modified click keeps the browser's behaviour", () => {
  const navigate = vi.fn();
  renderWithProvider(<Link to="/settings">Settings</Link>, { navigate });
  fireEvent.click(screen.getByRole("link"), { ctrlKey: true });
  expect(navigate).not.toHaveBeenCalled();
});
