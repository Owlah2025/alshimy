import test from "node:test";
import assert from "node:assert/strict";
import { noteSignOutFrom, signOutInProgressAt, workspaceRedirect, workspaceRoleOf } from "./surface-access";

test("names the role that owns the admin area and the student's account", () => {
  assert.equal(workspaceRoleOf("/admin"), "ADMIN");
  assert.equal(workspaceRoleOf("/admin/settings"), "ADMIN");
  assert.equal(workspaceRoleOf("/me"), "STUDENT");
  assert.equal(workspaceRoleOf("/me/attempts/1"), "STUDENT");
  for (const path of ["/", "/series", "/media", "/auth/login", "/administration", "/ar/admin", "relative/admin"]) {
    assert.equal(workspaceRoleOf(path), null, `${path} is not a role area`);
  }
});

test("a visitor with no session is asked to sign in and returned to the page afterwards", () => {
  assert.equal(
    workspaceRedirect({ path: "/admin", resolution: "ANONYMOUS" }),
    "/auth/login?returnTo=%2Fadmin",
  );
  assert.equal(
    workspaceRedirect({ path: "/admin/settings?tab=channels", resolution: "ANONYMOUS" }),
    "/auth/login?returnTo=%2Fadmin%2Fsettings%3Ftab%3Dchannels",
  );
  assert.equal(workspaceRedirect({ path: "/me", resolution: "ANONYMOUS" }), "/auth/login?returnTo=%2Fme");
});

test("nothing moves a signed-in principal, an unresolved session, or a public page", () => {
  // A signed-in student on an admin page is refused by the server and shown the not-allowed page
  // by the admin layout; the client guard does not guess a destination for them.
  assert.equal(workspaceRedirect({ path: "/admin", resolution: "AUTHENTICATED" }), null);
  assert.equal(workspaceRedirect({ path: "/admin", resolution: "UNRESOLVED" }), null);
  assert.equal(workspaceRedirect({ path: "/series", resolution: "ANONYMOUS" }), null);
  assert.equal(workspaceRedirect({ path: "/", resolution: "ANONYMOUS" }), null);
});

test("a sign-out keeps its own navigation: the page it left is not turned into a sign-in prompt", () => {
  // Without this the guard replaced /auth/login?reason=signed-out with /auth/login?returnTo=<that
  // page>, dropping the notice and returning the next person on the machine to the previous one's page.
  assert.equal(
    workspaceRedirect({ path: "/admin", resolution: "ANONYMOUS", signingOutFrom: "/admin" }),
    null,
  );
  // It exempts only the path the sign-out started from.
  assert.equal(
    workspaceRedirect({ path: "/admin/settings", resolution: "ANONYMOUS", signingOutFrom: "/admin" }),
    "/auth/login?returnTo=%2Fadmin%2Fsettings",
  );
});

test("the sign-out exemption ends as soon as the visitor is somewhere else", () => {
  noteSignOutFrom("/admin/series");
  assert.equal(signOutInProgressAt("/admin/series"), "/admin/series");
  assert.equal(signOutInProgressAt("/auth/login"), null);
  // Coming back to the same page later, signed out, is an ordinary visit again.
  assert.equal(signOutInProgressAt("/admin/series"), null);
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
