import { expect, test } from "vitest";
import { deleteLine } from "./deleteLine";
import { type MessageKey, t } from "./messages";

test("the delete line counts the transactions of an account or a portfolio", () => {
  for (const kind of ["account", "portfolio"] as const) {
    const name = "Main";
    expect(deleteLine(kind, name, 0)).toBe(
      t(`${kind}.delete.line` as MessageKey, { name }),
    );
    expect(deleteLine(kind, name, 1)).toBe(
      t(`${kind}.delete.transactions.one` as MessageKey, { name }),
    );
    expect(deleteLine(kind, name, 3)).toBe(
      t(`${kind}.delete.transactions` as MessageKey, {
        name,
        count: String(3),
      }),
    );
  }
});
