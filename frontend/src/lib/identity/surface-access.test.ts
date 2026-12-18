import test from "node:test";
import assert from "node:assert/strict";
import { noteSignOutFrom, signOutInProgressAt, workspaceRedirect, workspaceRoleOf } from "./surface-access";

test("names the role that owns each workspace, in both route shapes", () => {
  assert.equal(workspaceRoleOf("/ar/admin"), "ADMIN");
  assert.equal(workspaceRoleOf("/en/admin/users/abc"), "ADMIN");
  assert.equal(workspaceRoleOf("/ar/instructor/courses/x"), "INSTRUCTOR");
  assert.equal(workspaceRoleOf("/instructor/courses"), "INSTRUCTOR");
  assert.equal(workspaceRoleOf("/en/learn/dashboard"), "STUDENT");
  for (const path of ["/", "/ar", "/ar/catalog", "/en/instructors/someone", "/ar/access", "/staff", "/staff/accept", "/auth/login", "/ar/learning", "relative/admin"]) {
    assert.equal(workspaceRoleOf(path), null, `${path} is not a role workspace`);
  }
});

test("a visitor with no session is asked to sign in and returned to the page afterwards", () => {
  assert.equal(
    workspaceRedirect({ path: "/ar/learn/dashboard", resolution: "ANONYMOUS", role: null, locale: "ar" }),
    "/auth/login?returnTo=%2Far%2Flearn%2Fdashboard",
  );
  assert.equal(
    workspaceRedirect({ path: "/en/instructor/courses/c1?step=pricing", resolution: "ANONYMOUS", role: null, locale: "en" }),
    "/auth/login?returnTo=%2Fen%2Finstructor%2Fcourses%2Fc1%3Fstep%3Dpricing",
  );
});

test("a principal on another role's workspace is sent to their own", () => {
  assert.equal(workspaceRedirect({ path: "/ar/admin", resolution: "AUTHENTICATED", role: "STUDENT", locale: "ar" }), "/ar/learn/dashboard");
  assert.equal(workspaceRedirect({ path: "/en/instructor", resolution: "AUTHENTICATED", role: "STUDENT", locale: "en" }), "/en/learn/dashboard");
  assert.equal(workspaceRedirect({ path: "/ar/admin/users", resolution: "AUTHENTICATED", role: "INSTRUCTOR", locale: "ar" }), "/ar/instructor");
  assert.equal(workspaceRedirect({ path: "/ar/learn/dashboard", resolution: "AUTHENTICATED", role: "INSTRUCTOR", locale: "ar" }), "/ar/instructor");
  // An Administrator is refused Instructor and Student endpoints too, so is not let onto them.
  assert.equal(workspaceRedirect({ path: "/en/instructor/courses", resolution: "AUTHENTICATED", role: "ADMIN", locale: "en" }), "/en/admin");
  assert.equal(workspaceRedirect({ path: "/en/learn/history", resolution: "AUTHENTICATED", role: "ADMIN", locale: "en" }), "/en/admin");
});

test("nothing moves a principal on their own workspace, an unresolved session, or a public page", () => {
  assert.equal(workspaceRedirect({ path: "/ar/admin/users", resolution: "AUTHENTICATED", role: "ADMIN", locale: "ar" }), null);
  assert.equal(workspaceRedirect({ path: "/ar/instructor", resolution: "AUTHENTICATED", role: "INSTRUCTOR", locale: "ar" }), null);
  assert.equal(workspaceRedirect({ path: "/en/learn/courses/x", resolution: "AUTHENTICATED", role: "STUDENT", locale: "en" }), null);
  for (const role of [null, "STUDENT", "ADMIN"] as const) {
    assert.equal(workspaceRedirect({ path: "/ar/admin", resolution: "UNRESOLVED", role, locale: "ar" }), null);
  }
  assert.equal(workspaceRedirect({ path: "/ar/catalog", resolution: "ANONYMOUS", role: null, locale: "ar" }), null);
  assert.equal(workspaceRedirect({ path: "/ar/access", resolution: "ANONYMOUS", role: null, locale: "ar" }), null);
  // A session whose role is unknown is not guessed into any workspace.
  assert.equal(workspaceRedirect({ path: "/ar/admin", resolution: "AUTHENTICATED", role: null, locale: "ar" }), null);
  assert.equal(
    workspaceRedirect({ path: "/ar/admin", resolution: "AUTHENTICATED", role: "AUDITOR" as never, locale: "ar" }),
    null,
  );
});

test("a sign-out keeps its own navigation: the workspace it left is not turned into a sign-in prompt", () => {
  // Without this the guard replaced /login?reason=signed-out with /login?returnTo=<that workspace>,
  // dropping the notice and returning the next person on the machine to the previous one's workspace.
  assert.equal(
    workspaceRedirect({ path: "/en/learn/dashboard", resolution: "ANONYMOUS", role: null, locale: "en", signingOutFrom: "/en/learn/dashboard" }),
    null,
  );
  // It exempts only the path the sign-out started from.
  assert.equal(
    workspaceRedirect({ path: "/en/learn/history", resolution: "ANONYMOUS", role: null, locale: "en", signingOutFrom: "/en/learn/dashboard" }),
    "/auth/login?returnTo=%2Fen%2Flearn%2Fhistory",
  );
  // And never a signed-in principal of another role.
  assert.equal(
    workspaceRedirect({ path: "/ar/admin", resolution: "AUTHENTICATED", role: "STUDENT", locale: "ar", signingOutFrom: "/ar/admin" }),
    "/ar/learn/dashboard",
  );
});

test("the sign-out exemption ends as soon as the visitor is somewhere else", () => {
  noteSignOutFrom("/ar/instructor/courses");
  assert.equal(signOutInProgressAt("/ar/instructor/courses"), "/ar/instructor/courses");
  assert.equal(signOutInProgressAt("/auth/login"), null);
  // Coming back to the same workspace later, signed out, is an ordinary visit again.
  assert.equal(signOutInProgressAt("/ar/instructor/courses"), null);
});

test("sign-out records where it started before clearing the session", async () => {
  const fs = await import("node:fs");
  const path = await import("node:path");
  const frontend = process.cwd().endsWith("/frontend") ? process.cwd() : path.join(process.cwd(), "frontend");
  const source = fs.readFileSync(path.join(frontend, "src/components/layout/sign-out-button.tsx"), "utf8");
  const noted = source.indexOf("noteSignOutFrom(window.location.pathname)");
  const cleared = source.indexOf("clearSession();");
  assert.ok(noted > 0 && cleared > noted, "the sign-out must note its path before clearing the session");
});

test("a visitor with no session on a Course or Lesson page keeps the page's own uniform unavailable state", () => {
  // A suspended Account resolves exactly like no session; sending it to sign in would single out a
  // suspension among denials that must all read the same (D-063, T042).
  for (const path of [
    "/en/learn/courses/c0000000-0000-0000-0000-000000000001",
    "/en/learn/courses/c0000000-0000-0000-0000-000000000001/lessons/30000000-0000-0000-0000-000000000001",
    "/learn/courses/x",
  ]) {
    assert.equal(workspaceRedirect({ path, resolution: "ANONYMOUS", role: null, locale: "en" }), null, path);
  }
  // The rest of the Student workspace still asks a visitor to sign in.
  assert.equal(
    workspaceRedirect({ path: "/en/learn/dashboard", resolution: "ANONYMOUS", role: null, locale: "en" }),
    "/auth/login?returnTo=%2Fen%2Flearn%2Fdashboard",
  );
  assert.equal(
    workspaceRedirect({ path: "/ar/learn/history", resolution: "ANONYMOUS", role: null, locale: "ar" }),
    "/auth/login?returnTo=%2Far%2Flearn%2Fhistory",
  );
  // And another role on a Course page is still sent to its own workspace.
  assert.equal(
    workspaceRedirect({ path: "/ar/learn/courses/x", resolution: "AUTHENTICATED", role: "INSTRUCTOR", locale: "ar" }),
    "/ar/instructor",
  );
});
