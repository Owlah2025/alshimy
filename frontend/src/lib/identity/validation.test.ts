import assert from "node:assert/strict";
import test from "node:test";
import { asciiEmail } from "./validation";

test("an address with any character outside ASCII is refused (BR-A7)", () => {
  for (const email of ["name@example.com", "  First.Last+tag@Example.com ", ""]) {
    assert.equal(asciiEmail(email), true, email);
  }
  for (const email of ["admin@masj\u0130d.example", "mar\u212A@masjid.example", "\u0623\u062D\u0645\u062F@example.com", "name\u0663@example.com"]) {
    assert.equal(asciiEmail(email), false, email);
  }
});
