import test from "node:test";
import assert from "node:assert/strict";
import { isPrivilegedSurface } from "./restricted-navigation";

test("recognises the signed-in surfaces", () => {
  for (const path of ["/admin", "/admin/settings", "/admin/series/1", "/me", "/me/awards"]) {
    assert.equal(isPrivilegedSurface(path), true, `expected ${path} privileged`);
  }
});

test("leaves public and identity screens alone", () => {
  // Sign-out lives on the ordinary chrome, so redirecting away from these
  // would trap a restricted visitor rather than help them.
  for (const path of [
    "/",
    "/auth/login",
    "/auth/signup",
    "/auth/reset",
    "/auth/password-change",
    "/series",
    "/ask",
    "/about",
  ]) {
    assert.equal(isPrivilegedSurface(path), false, `expected ${path} public`);
  }
});

test("does not match a lookalike prefix", () => {
  // A route that merely starts with the same letters is a different route.
  assert.equal(isPrivilegedSurface("/administration"), false);
  assert.equal(isPrivilegedSurface("/media"), false);
});

test("ignores anything that is not an origin-relative path", () => {
  assert.equal(isPrivilegedSurface(""), false);
  assert.equal(isPrivilegedSurface("admin"), false);
  assert.equal(isPrivilegedSurface("https://alshimy.example/admin"), false);
});
