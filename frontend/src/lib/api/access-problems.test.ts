import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { en } from "../i18n/dictionaries/en";
import { ar } from "../i18n/dictionaries/ar";
import { EXPIRY_REQUIRED_PROBLEM, isExpiryRequired } from "./access-problems";
import { ProblemError } from "./problem";

function problem(type: string, status = 409) {
  return new ProblemError({ type, title: "Course access expiry is not configured", status, code: "CONFLICT" });
}

test("recognises the missing-access-expiry refusal by its problem type, and nothing else", () => {
  assert.equal(isExpiryRequired(problem(`https://api.gradex.com/problems/${EXPIRY_REQUIRED_PROBLEM}`)), true);
  assert.equal(isExpiryRequired(problem(EXPIRY_REQUIRED_PROBLEM)), true);
  for (const other of [
    "https://api.gradex.com/problems/purchase-request-state-conflict",
    "https://api.gradex.com/problems/purchase-quote-expired",
    `https://api.gradex.com/problems/not-${EXPIRY_REQUIRED_PROBLEM}`,
  ]) {
    assert.equal(isExpiryRequired(problem(other)), false, other);
  }
  assert.equal(isExpiryRequired(new Error(EXPIRY_REQUIRED_PROBLEM)), false);
  assert.equal(isExpiryRequired(undefined), false);
});

test("the refusal is said in each language, names the section that fixes it, and is not the server's English", () => {
  for (const [dictionary, script] of [[en, /[A-Za-z]/], [ar, /[؀-ۿ]/]] as const) {
    const copy = dictionary.adminAccess.purchases;
    for (const sentence of [copy.expiryRequired, copy.bundleExpiryRequired]) {
      assert.match(sentence, script);
      assert.ok(sentence.includes(dictionary.adminAccess.expiry.title), `${sentence} does not name the form that fixes it`);
      assert.ok(!sentence.includes("Set the Course access expiry before confirming payment"));
    }
  }
  // The Arabic sentences carry no Latin text at all.
  assert.doesNotMatch(ar.adminAccess.purchases.expiryRequired, /[A-Za-z]/);
});

test("the course-access page moves the Admin to the expiry form for the refused Course", () => {
  const frontend = process.cwd().endsWith("/frontend") ? process.cwd() : path.join(process.cwd(), "frontend");
  const root = path.join(frontend, "src");
  const panel = fs.readFileSync(path.join(root, "components/admin/purchase-requests.tsx"), "utf8");
  const page = fs.readFileSync(path.join(root, "app/[locale]/admin/course-access/page.tsx"), "utf8");
  assert.match(panel, /isExpiryRequired\(cause\)/);
  assert.match(panel, /onExpiryRequired\?\.\(bundle \? undefined : pending\.request\.course_id\)/);
  assert.match(page, /<PurchaseRequestsPanel onExpiryRequired=\{showExpiryFor\} \/>/);
  assert.match(page, /setSelectedCourseId\(courseId\)/);
  assert.match(page, /getElementById\("access-expiry-date"\)/);
});
