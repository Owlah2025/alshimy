import assert from "node:assert/strict";
import test from "node:test";

import { filsToKwdInput, parseKwdToFils } from "./currency";

test("typed KWD amounts become exact integer fils", () => {
  assert.equal(parseKwdToFils("30"), 30000);
  assert.equal(parseKwdToFils("30.000"), 30000);
  assert.equal(parseKwdToFils("8.1"), 8100);
  assert.equal(parseKwdToFils("0.005"), 5);
  assert.equal(parseKwdToFils(" 12.5 "), 12500);
  assert.equal(parseKwdToFils("0"), 0);
  // Arabic-Indic digits and the Arabic decimal separator, as an Arabic keyboard types them.
  assert.equal(parseKwdToFils("١٢٫٥"), 12500);
});

test("anything that is not a KWD amount is refused, never rounded", () => {
  // A comma is ambiguous between a thousands separator and a decimal point, so it is refused.
  for (const value of ["", "abc", "-1", "1.2345", "1e3", ".5", "1.", "12 500", "99999999", "1,500", "9,5"]) {
    assert.equal(parseKwdToFils(value), null, `"${value}" must be refused`);
  }
});

test("the editable form round-trips through the parser", () => {
  for (const fils of [0, 5, 8100, 30000, 1234567]) {
    assert.equal(parseKwdToFils(filsToKwdInput(fils)), fils);
  }
  assert.equal(filsToKwdInput(null), "");
  assert.equal(filsToKwdInput(undefined), "");
});
