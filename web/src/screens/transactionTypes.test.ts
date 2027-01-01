import { expect, test } from "vitest";
import { typeIconNames, typeName } from "./transactionTypes";

test("exchange is named Exchange and has the transfer icon", () => {
  expect(typeName("exchange")).toBe("Exchange");
  expect(typeIconNames.exchange).toBe("transfer");
});
