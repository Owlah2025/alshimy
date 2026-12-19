import assert from "node:assert/strict";
import { test } from "node:test";
import { outcomeOfPing } from "./admin-gate";

test("only 204 lets the admin area render", () => {
  assert.deepEqual(outcomeOfPing(204), { kind: "allow" });
  for (const status of [200, 201, 301, 302, 304]) {
    assert.notEqual(outcomeOfPing(status).kind, "allow", `${status} must not open the admin area`);
  }
});

test("401 asks to sign in and 403 is not allowed", () => {
  assert.deepEqual(outcomeOfPing(401), { kind: "sign-in" });
  assert.deepEqual(outcomeOfPing(403), { kind: "forbidden" });
});

test("anything else fails closed", () => {
  for (const status of [400, 404, 429, 500, 502, 503]) {
    assert.deepEqual(outcomeOfPing(status), { kind: "fault", status });
  }
});
