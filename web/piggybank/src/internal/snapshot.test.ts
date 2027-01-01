// @vitest-environment node
import { describe, expect, it } from "vitest";
import { formSnapshot } from "./snapshot";

const data = (entries: [string, string][]) => {
  const form = new FormData();
  for (const [name, value] of entries) form.append(name, value);
  return form;
};

describe("formSnapshot", () => {
  it("gives the same string for the same entries in the same order", () => {
    expect(formSnapshot(data([["name", "House"]]))).toBe(
      formSnapshot(data([["name", "House"]])),
    );
  });

  it("gives another string when a value changes", () => {
    expect(formSnapshot(data([["name", "House"]]))).not.toBe(
      formSnapshot(data([["name", "Home"]])),
    );
  });

  it("gives another string when an entry is added", () => {
    expect(formSnapshot(data([["name", "House"]]))).not.toBe(
      formSnapshot(
        data([
          ["name", "House"],
          ["currency", "EUR"],
        ]),
      ),
    );
  });

  it("gives the same string for two different files", () => {
    const first = new FormData();
    first.append("icon", new File(["one"], "one.svg"));
    const second = new FormData();
    second.append("icon", new File(["two"], "two.svg"));
    expect(formSnapshot(first)).toBe(formSnapshot(second));
  });
});
