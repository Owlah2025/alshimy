import assert from "node:assert/strict";
import test from "node:test";
import { asciiEmail, validEmail } from "./validation";

test("an address with any character outside ASCII is refused (BR-A7)", () => {
  for (const email of ["name@example.com", "  First.Last+tag@Example.com ", ""]) {
    assert.equal(asciiEmail(email), true, email);
  }
  for (const email of ["admin@masj\u0130d.example", "mar\u212A@masjid.example", "\u0623\u062D\u0645\u062F@example.com", "name\u0663@example.com"]) {
    assert.equal(asciiEmail(email), false, email);
  }
});

test("direction marks around a pasted address are ignored, and inside it they are not", () => {
  const email = "name@example.com";
  for (const pasted of [`\u200F${email}`, `${email}\u200F`, `\u200E${email}\u200E`, `\u202A${email}\u202C`, ` \u2067${email}\u2069 `, `\u061C${email}`]) {
    assert.equal(asciiEmail(pasted), true, JSON.stringify(pasted));
    assert.equal(validEmail(pasted), true, JSON.stringify(pasted));
  }
  for (const pasted of ["na\u200Fme@example.com", "name@exam\u200Eple.com", `${email}\u200B`]) {
    assert.equal(asciiEmail(pasted), false, JSON.stringify(pasted));
  }
});
