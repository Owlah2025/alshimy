import test from "node:test";
import assert from "node:assert/strict";
import type { SessionRole } from "./return-to";
import {
  neutralRoot,
  passwordChangePath,
  postAuthenticationDestination,
  postLoginDestination,
  postPasswordChangeDestination,
  roleRoot,
  safeReturnTo,
  withReturnTo,
} from "./return-to";

test("keeps internal paths, including query and fragment", () => {
  assert.equal(safeReturnTo("/courses"), "/courses");
  assert.equal(safeReturnTo("/courses?page=2"), "/courses?page=2");
  assert.equal(safeReturnTo("/courses#lesson-3"), "/courses#lesson-3");
  assert.equal(safeReturnTo("/courses/kuwait-101"), "/courses/kuwait-101");
});

test("rejects destinations that leave this origin", () => {
  // Each of these navigates off-origin while looking path-like to a naive
  // "starts with a slash" check.
  for (const hostile of [
    "https://evil.example/steal",
    "//evil.example/steal",
    "/\\evil.example",
    "\\\\evil.example",
    "javascript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "http://evil.example",
    // These look harmless and become "//evil.example" once their dots are taken out.
    "/.//evil.example",
    "/..//evil.example",
    "/%2e//evil.example",
    "/courses/..//evil.example",
  ]) {
    assert.equal(safeReturnTo(hostile), null, `expected null for ${hostile}`);
  }
});

test("rejects control characters and oversized values", () => {
  assert.equal(safeReturnTo("/courses\nSet-Cookie: a=b"), null);
  assert.equal(safeReturnTo("/courses\u0000"), null);
  assert.equal(safeReturnTo("/courses\u007f"), null);
  assert.equal(safeReturnTo(`/${"a".repeat(512)}`), null);
});

test("rejects non-strings and empty values", () => {
  for (const value of [null, undefined, "", 42, {}, [], true]) {
    assert.equal(safeReturnTo(value), null);
  }
});

test("refuses to loop back into admission or the API surface", () => {
  assert.equal(safeReturnTo("/auth/login"), null);
  assert.equal(safeReturnTo("/auth/signup"), null);
  assert.equal(safeReturnTo("/auth/verify-email"), null);
  assert.equal(safeReturnTo("/auth/verify-email/result"), null);
  assert.equal(safeReturnTo("/api/v1/session"), null);
});

test("does not treat a lookalike prefix as blocked", () => {
  // "/auth/logins" is a different route from "/auth/login" and must survive.
  assert.equal(safeReturnTo("/auth/logins"), "/auth/logins");
  assert.equal(safeReturnTo("/registered-courses"), "/registered-courses");
});

test("prefers a safe destination and falls back to the role root", () => {
  assert.equal(postLoginDestination("STUDENT", "/series"), "/series");
  assert.equal(postLoginDestination("STUDENT", "https://evil.example"), roleRoot("STUDENT"));
  assert.equal(postLoginDestination("ADMIN", null), roleRoot("ADMIN"));
});

test("maps every role to its home surface", () => {
  assert.equal(roleRoot("STUDENT"), "/");
  assert.equal(roleRoot("ADMIN"), "/admin");
});

test("carries a validated destination across an admission hop", () => {
  assert.equal(
    withReturnTo("/auth/verify-email", "/courses/kuwait-101"),
    "/auth/verify-email?returnTo=%2Fcourses%2Fkuwait-101",
  );
  assert.equal(
    withReturnTo("/auth/login", "/courses?page=2"),
    "/auth/login?returnTo=%2Fcourses%3Fpage%3D2",
  );
});

test("drops a hostile destination at every admission hop", () => {
  // Each hop is its own entry point, so each revalidates rather than trusting
  // that an earlier screen checked the value. A hostile destination must not
  // survive the hop in any form, raw or encoded.
  const hostile = [
    "https://evil.example/steal",
    "//evil.example/steal",
    "/\\evil.example",
    "\\\\evil.example",
    "javascript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "http://evil.example",
    "/courses\u0000",
    "/courses\nSet-Cookie: a=b",
  ];
  for (const step of ["/auth/login", "/auth/signup", "/auth/verify-email", "/auth/reset"]) {
    for (const value of hostile) {
      assert.equal(
        withReturnTo(step, value),
        step,
        `expected ${step} to drop ${JSON.stringify(value)}`,
      );
    }
  }
});

test("does not let an admission step become its own destination", () => {
  // Forwarding a destination that points back into admission would loop the
  // journey, so those roots are refused and the hop stays plain.
  for (const looping of [
    "/auth/login",
    "/auth/signup",
    "/auth/verify-email",
    "/api/v1/session",
  ]) {
    assert.equal(withReturnTo("/auth/verify-email", looping), "/auth/verify-email");
  }
});

test("treats absent and non-string destinations as no destination", () => {
  for (const empty of [null, undefined, "", 42, {}, []]) {
    assert.equal(withReturnTo("/auth/login", empty), "/auth/login");
  }
});

test("a restricted principal goes to the password change, whatever it asked for", () => {
  // Signing in successfully and then being refused every screen: a restricted
  // principal must reach the one screen it can act on.
  assert.equal(postAuthenticationDestination("ADMIN", null, true), passwordChangePath);
  assert.equal(
    postAuthenticationDestination("ADMIN", "/admin/settings", true),
    `${passwordChangePath}?returnTo=%2Fadmin%2Fsettings`,
  );
});

test("an unrestricted principal is routed normally", () => {
  assert.equal(postAuthenticationDestination("STUDENT", "/series", false), "/series");
  assert.equal(postAuthenticationDestination("ADMIN", null, false), roleRoot("ADMIN"));
});

test("a destination survives recovery and mandatory password change", () => {
  const destination = "/series/%D8%A7%D9%84%D8%B9%D9%82%D9%8A%D8%AF%D8%A9?lesson=1";
  const recoveryStep = withReturnTo("/auth/reset", destination);
  const afterRecovery = new URL(recoveryStep, "https://alshimy.test").searchParams.get("returnTo");
  const passwordStep = postAuthenticationDestination("STUDENT", afterRecovery, true);
  const afterPassword = new URL(passwordStep, "https://alshimy.test").searchParams.get("returnTo");

  assert.equal(postPasswordChangeDestination("STUDENT", afterPassword), destination);
});

test("recovery drops a hostile destination and falls back to the student's home", () => {
  const recoveryStep = withReturnTo("/auth/reset", "https://evil.example/steal");
  const destination = new URL(recoveryStep, "https://alshimy.test").searchParams.get("returnTo");

  assert.equal(recoveryStep, "/auth/reset");
  assert.equal(postAuthenticationDestination("STUDENT", destination, false), "/");
});

test("the password-change screen is never an accepted destination", () => {
  // Otherwise a crafted link could park an unrestricted visitor on a form they
  // have no reason to complete.
  assert.equal(safeReturnTo(passwordChangePath), null);
  assert.equal(safeReturnTo(`${passwordChangePath}/anything`), null);
  assert.equal(withReturnTo("/auth/login", passwordChangePath), "/auth/login");
});

test("a completed change lands each role on its own authorized surface", () => {
  assert.equal(postPasswordChangeDestination("ADMIN", null), "/admin");
  assert.equal(postPasswordChangeDestination("STUDENT", null), roleRoot("STUDENT"));
});

test("a completed change still honours the destination the visitor was interrupted on", () => {
  assert.equal(postPasswordChangeDestination("ADMIN", "/admin/settings"), "/admin/settings");
  // But not a hostile one, revalidated here like at every other hop.
  assert.equal(postPasswordChangeDestination("ADMIN", "https://evil.example"), "/admin");
});

/**
 * Regression: an unrecognised runtime role is answered with "no home surface", not with one.
 *
 * The role reaching `roleRoot` is read off `GET /session` and cast without validation, so an
 * unrecognised role must not fall through to `undefined`, and must not be mapped onto the student's
 * surface either: being unclassifiable is not evidence of being a student.
 */
const UNKNOWN_ROLE = "SUPPORT" as unknown as SessionRole;
const ROLE_SURFACE_PREFIXES = ["/admin", "/me"];

function namesARoleSurface(path: string): boolean {
  return ROLE_SURFACE_PREFIXES.some((prefix) => path === prefix || path.startsWith(`${prefix}/`));
}

test("every known role still resolves to its own surface", () => {
  assert.equal(roleRoot("STUDENT"), "/");
  assert.equal(roleRoot("ADMIN"), "/admin");
});

test("an unrecognised role resolves to no surface at all", () => {
  assert.equal(roleRoot(UNKNOWN_ROLE), null);
});

test("an unrecognised role is never given an admin or student destination", () => {
  const destination = postLoginDestination(UNKNOWN_ROLE, undefined);
  assert.equal(
    namesARoleSurface(destination),
    false,
    `post-login sent an unknown role to a role surface: ${destination}`,
  );
  assert.equal(destination, neutralRoot);
});

test("post-login navigation is a deterministic string for every role", () => {
  for (const role of ["STUDENT", "ADMIN", UNKNOWN_ROLE] as SessionRole[]) {
    const first = postLoginDestination(role, undefined);
    assert.equal(typeof first, "string");
    assert.notEqual(first.length, 0);
    assert.equal(postLoginDestination(role, undefined), first);
  }
});

/**
 * A validated caller destination still wins for every role, including an unknown one: the visitor
 * asked to go somewhere the application already deemed safe, and failing to classify their role is
 * not a reason to discard it.
 */
test("a safe requested destination still wins, including for an unrecognised role", () => {
  assert.equal(postLoginDestination(UNKNOWN_ROLE, "/series"), "/series");
  assert.equal(postLoginDestination("ADMIN", "/series"), "/series");
});

/** A restricted principal is still sent to the password change first, whatever its role. */
test("an unrecognised role with a restricted credential still reaches the password change", () => {
  assert.equal(postAuthenticationDestination(UNKNOWN_ROLE, undefined, true), passwordChangePath);
  assert.equal(postAuthenticationDestination(UNKNOWN_ROLE, undefined, false), neutralRoot);
});
