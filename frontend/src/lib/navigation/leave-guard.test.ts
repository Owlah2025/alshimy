import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { activeLeaveGuards, confirmLeave, leaveMessage, leavesScope, registerLeaveGuard } from "./leave-guard";

test("a path leaves a scope only across a whole segment", () => {
  assert.equal(leavesScope("/en/instructor", "/en/instructor"), false);
  assert.equal(leavesScope("/en/instructor", "/en/instructor/courses?step=PRICING"), false);
  assert.equal(leavesScope("/en/instructor/", "/en/instructor/courses"), false);
  assert.equal(leavesScope("/en/instructor", "/en/instructors"), true);
  assert.equal(leavesScope("/en/instructor", "/ar/instructor/courses"), true);
  assert.equal(leavesScope("/en/instructor", "/"), true);
  assert.equal(leavesScope("", "/anywhere"), false);
});

test("leaving asks only while a guard holds work, and a no keeps the page", () => {
  assert.equal(confirmLeave("/", () => false), true, "nothing registered: go freely");
  const unregister = registerLeaveGuard({ scope: () => "/en/instructor", message: () => "Uploads would stop" });
  try {
    assert.equal(leaveMessage("/en/instructor/courses"), null, "moving inside the workspace is free");
    assert.equal(leaveMessage("/ar/instructor/courses"), "Uploads would stop", "a language switch leaves it");
    const asked: string[] = [];
    assert.equal(confirmLeave("/auth/login", (message) => (asked.push(message), false)), false);
    assert.equal(confirmLeave("/auth/login", () => true), true);
    assert.deepEqual(asked, ["Uploads would stop"]);
  } finally {
    unregister();
  }
  assert.equal(activeLeaveGuards(), 0);
  assert.equal(leaveMessage("/auth/login"), null);
});

test("links, the language switch, sign out, the queue and each upload control ask before leaving", () => {
  let directory = process.cwd();
  while (!fs.existsSync(path.join(directory, "src", "app"))) directory = path.dirname(directory);
  const read = (file: string) => fs.readFileSync(path.join(directory, "src", file), "utf8");
  const hook = read("components/common/leave-guard.tsx");
  assert.match(hook, /addEventListener\("click", onDocumentClick, true\)/, "links are asked about in the capture phase");
  assert.match(hook, /event\.preventDefault\(\);\s*event\.stopPropagation\(\);/);
  assert.match(read("components/common/language-toggle.tsx"), /if \(!confirmLeave\(target\)\) return;\s*setLocale\(next\);/);
  assert.match(read("components/layout/sign-out-button.tsx"), /if \(!confirmLeave\(routes\.login\)\) return;\s*const csrf/);
  assert.match(read("components/instructor/upload-manager-provider.tsx"), /useLeaveGuard\(\s*sending,\s*\(\) => `\/\$\{localeRef\.current\}\/instructor`/);
  assert.match(read("components/instructor/resumable-upload-controls.tsx"), /useLeaveGuard\(\s*warnBeforeLeaving,/);
});
