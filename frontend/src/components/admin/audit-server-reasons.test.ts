import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { SERVER_WRITTEN_REASONS } from "./audit-server-reasons";
import { en } from "../../lib/i18n/dictionaries/en";
import { ar } from "../../lib/i18n/dictionaries/ar";

function backendInternal(): string {
  const root = process.cwd().endsWith("/frontend") ? path.dirname(process.cwd()) : process.cwd();
  return path.join(root, "backend", "internal");
}

function goSources(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) return goSources(full);
    return entry.name.endsWith(".go") && !entry.name.endsWith("_test.go") ? [full] : [];
  });
}

/** Every reason sentence the backend writes itself: `Reason: "..."` and literals in audit inserts. */
function backendReasons(): Set<string> {
  const found = new Set<string>();
  for (const file of goSources(backendInternal())) {
    const source = fs.readFileSync(file, "utf8");
    for (const match of source.matchAll(/Reason:\s*"([^"]+)"/g)) found.add(match[1]!);
    for (const insert of source.matchAll(/INSERT INTO audit_events/g)) {
      let chunk = source.slice(insert.index! + insert[0].length, insert.index! + insert[0].length + 900);
      const end = chunk.indexOf("`");
      if (end >= 0) chunk = chunk.slice(0, end);
      for (const literal of chunk.matchAll(/'([A-Z][^']{6,})'/g)) if (literal[1]!.includes(" ")) found.add(literal[1]!);
    }
    // A reason built by a helper (`lifecycleAuditReason`, `lessonReleaseReason`, …) and passed on as
    // a variable: every capitalised sentence such a function returns.
    for (const helper of source.matchAll(/^func \w*[Rr]eason\w*\([^)]*\) string \{\n([\s\S]*?)\n\}/gm)) {
      for (const literal of helper[1]!.matchAll(/"([A-Z][^"]*\s[^"]*)"/g)) found.add(literal[1]!);
    }
  }
  return found;
}

test("every server-written audit reason is either labelled or shown as recorded automatically", () => {
  const reasons = backendReasons();
  // Not vacuous: the scan must see both the Go literals and the SQL insert literals.
  assert.ok(reasons.has("privileged read: user directory search"), "Go Reason literal not found by the scan");
  assert.ok(reasons.has("Course access invitation approved"), "SQL audit insert literal not found by the scan");
  assert.ok(reasons.has("Course delisted by Admin"), "reason returned by a helper function not found by the scan");
  const labelled = en.adminAudit.reasonLabels as Record<string, string>;
  const missing = [...reasons].filter((reason) => !SERVER_WRITTEN_REASONS.has(reason) && !(reason in labelled));
  assert.deepEqual(missing, [], "add each to audit-server-reasons.ts, or label it in both dictionaries");
});

test("a server-written reason that names what was looked at is labelled, not hidden", () => {
  for (const reason of SERVER_WRITTEN_REASONS) assert.ok(!reason.startsWith("privileged "), reason);
});

test("Arabic and English label the same audit reasons", () => {
  assert.deepEqual(
    Object.keys(ar.adminAudit.reasonLabels).sort(),
    Object.keys(en.adminAudit.reasonLabels).sort(),
  );
});

test("every audit target type the backend writes has a label in both languages", () => {
  const types = new Set<string>();
  for (const file of goSources(backendInternal())) {
    const source = fs.readFileSync(file, "utf8");
    for (const match of source.matchAll(/TargetType(?::|\s*=)\s*"([A-Z][A-Z_]+)"/g)) types.add(match[1]!);
  }
  // Not vacuous: both spellings — a struct field and a named constant — are seen.
  assert.ok(types.has("BUNDLE"), "TargetType struct literal not found by the scan");
  assert.ok(types.has("TRANSACTIONAL_EMAIL_DELIVERIES"), "TargetType constant not found by the scan");
  for (const dictionary of [en, ar]) {
    const labelled = dictionary.adminAudit.targets as Record<string, string>;
    const missing = [...types].filter((type) => !labelled[type]?.trim());
    assert.deepEqual(missing, [], "a raw target code would show in the Activity Center");
  }
});
