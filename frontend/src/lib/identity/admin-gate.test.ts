import assert from "node:assert/strict";
import { test } from "node:test";
import { carriesSession, outcomeOfPing, visitorAddress } from "./admin-gate";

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

test("only the API's session cookie counts as carrying a session", () => {
  assert.equal(carriesSession(["__Host-alshimy_session"]), true);
  assert.equal(carriesSession(["__Host-alshimy_session", "theme"]), true);
  assert.equal(carriesSession([]), false);
  assert.equal(carriesSession(["alshimy_session", "__Host-alshimy_anonymous"]), false);
});

test("only one forwarded address is passed on", () => {
  assert.equal(visitorAddress("203.0.113.7"), "203.0.113.7");
  assert.equal(visitorAddress(" 2001:db8::7 "), "2001:db8::7");
  for (const refused of [null, "", "203.0.113.7, 198.51.100.2", "203.0.113.7,198.51.100.2", "unknown", "203.0.113.7\r\nX-Evil: 1"]) {
    assert.equal(visitorAddress(refused), null, String(refused));
  }
});
