import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

import { strings } from "../../lib/strings";
import {
  passwordMaximum,
  passwordMinimum,
  passwordMistake,
  validPassword,
} from "../../lib/identity/validation";

/**
 * D-100: the password floor is eight characters, everywhere.
 *
 * The failure this guards against is not "the number is wrong" — it is the
 * number being right in one layer and stale in another, which is invisible
 * until a reader is refused by a rule the screen in front of them never
 * mentioned. Registration accepting eight while password reset still demanded
 * fifteen would be the same defect wearing a different hat.
 *
 * So these assert agreement rather than value: the Go constant against the
 * TypeScript constant, the Arabic sentences against both, and every screen
 * that asks for a password against the shared helper instead of a literal of
 * its own.
 */

function repoRoot(): string {
  const frontend = process.cwd().endsWith("/frontend")
    ? process.cwd()
    : path.join(process.cwd(), "frontend");
  return path.dirname(frontend);
}

function readFrontend(relative: string): string {
  return fs.readFileSync(path.join(repoRoot(), "frontend", "src", relative), "utf8");
}

function backendPasswordPolicy(): { min: number; max: number } {
  const source = fs.readFileSync(
    path.join(repoRoot(), "backend", "internal", "identity", "password.go"),
    "utf8",
  );
  const min = /MinPasswordRunes\s*=\s*(\d+)/.exec(source);
  const max = /MaxPasswordRunes\s*=\s*(\d+)/.exec(source);
  assert.ok(min && max, "backend/internal/identity/password.go no longer declares the bounds");
  return { min: Number(min![1]), max: Number(max![1]) };
}

const PASSWORD_SURFACES = [
  "components/auth/signup-form.tsx",
  "components/auth/password-change-form.tsx",
  "components/auth/reset-form.tsx",
];

test("the shipped minimum is eight characters in both layers", () => {
  const backend = backendPasswordPolicy();
  assert.equal(passwordMinimum, 8, "the client minimum is not the D-100 value");
  assert.equal(
    backend.min,
    passwordMinimum,
    `the Go minimum is ${backend.min} while the client enforces ${passwordMinimum}; ` +
      "one layer would accept a password the other refuses",
  );
  assert.equal(backend.max, passwordMaximum, "the two layers disagree about the maximum");
});

test("the boundary is exactly where the policy says it is", () => {
  assert.equal(validPassword("a".repeat(passwordMinimum - 1)), false, "seven characters were accepted");
  assert.equal(validPassword("a".repeat(passwordMinimum)), true, "eight characters were refused");
  assert.equal(validPassword("a".repeat(passwordMaximum)), true, "the maximum length was refused");
  assert.equal(validPassword("a".repeat(passwordMaximum + 1)), false, "over the maximum was accepted");
  assert.equal(validPassword(""), false, "an empty password was accepted");
});

// The bound is in Unicode characters, not bytes or UTF-16 units. An eight
// character Arabic passphrase is sixteen bytes and must still clear the floor,
// and an eight character emoji string is sixteen UTF-16 units and must too.
test("the boundary counts characters, not bytes or UTF-16 units", () => {
  assert.equal(validPassword("كلمةسرجد"), true, "an eight-character Arabic passphrase was refused");
  assert.equal(validPassword("😀".repeat(passwordMinimum)), true, "eight code points were refused");
  assert.equal(
    validPassword("😀".repeat(passwordMinimum - 1)),
    false,
    "seven code points passed because they were counted as fourteen units",
  );
});

test("every password sentence states the minimum the product actually enforces", () => {
  const stated = [
    strings.auth.common.passwordRule,
    strings.auth.common.passwordShort,
    strings.auth.common.passwordStillShort,
    strings.auth.passwordChange.weak,
    strings.auth.passwordChange.rejected,
  ];
  for (const sentence of stated) {
    assert.ok(
      sentence.includes(String(passwordMinimum)),
      `a password sentence does not state the enforced minimum: ${sentence}`,
    );
    assert.ok(
      !sentence.includes("15"),
      `a password sentence still states the superseded minimum: ${sentence}`,
    );
  }
});

test("no password screen restates the minimum as a literal of its own", () => {
  for (const surface of PASSWORD_SURFACES) {
    const source = readFrontend(surface);
    assert.ok(
      /minLength=\{passwordMinimum\}/.test(source),
      `${surface} does not take its minimum from the shared constant`,
    );
    assert.ok(
      !/minLength=\{\s*\d+\s*\}/.test(source),
      `${surface} hard-codes a password length beside the shared constant`,
    );
  }
});

/**
 * D-100: the reveal control sits on the reader's trailing edge without
 * landing on top of the value.
 *
 * The field is pinned to `dir="ltr"` because a password is an opaque sequence,
 * so its own inline-end is always the right — while the button follows the
 * page, which is always RTL, and sits on the left. The reserved space is
 * therefore the field's inline start. This asserts that it is, and that the fix
 * was not written as physical left/right offsets.
 */
test("the shared password field reserves space on the side the reveal control is on", () => {
  const source = readFrontend("components/ui/password-input.tsx");

  assert.ok(
    /cn\("ps-12", className\)/.test(source),
    "the field does not reserve space on its inline start, where the reveal control is",
  );
  assert.ok(
    /inset-y-0 end-0/.test(source),
    "the reveal control is no longer pinned to the logical inline end",
  );
  assert.ok(
    !/\b(left-\d|right-\d|pl-\d|pr-\d)\b/.test(source),
    "the password field positions the reveal control with physical offsets",
  );
  // The state has to reach a reader who is not looking at the icon.
  assert.ok(source.includes("aria-pressed={revealed}"), "the reveal state is icon-only");
  assert.ok(source.includes("aria-label={label}"), "the reveal control has no accessible name");
  // Masked by default: the initial state is the one that hides the value.
  assert.ok(
    /useState\(false\)/.test(source),
    "the password field does not start masked",
  );
});

/**
 * A finished step does not stay on the screen beside the next one: an address with a live «ابعت الكود» under "accepted" was
 * pressed again. These hold what a picture does not show: that one step is there at a time, and that only the server's answer
 * leads to the next one.
 */
test("a step of a new password replaces the one before it", () => {
  const source = readFrontend("components/auth/reset-form.tsx");
  assert.match(source, /\{step === "email" \? \(\s*<EmailStep/);
  assert.match(source, /\{step === "code" && waiting \? \(\s*<CodeStep/);
  assert.match(source, /\{step === "password" \? \(\s*<PasswordStep/);
  const code = readFrontend("components/auth/code-step.tsx");
  assert.ok(code.includes("askAgain"), "the step with the code offers no way to ask again");
  assert.match(source, /back=\{\{ href: signIn, label: strings\.auth\.page\.backToSignIn \}\}/);
});

test("only the server's answer leads to the next step", () => {
  const source = readFrontend("components/auth/reset-form.tsx");
  assert.match(source, /onAsked\(pendingCode\(await humanCheck\.send\(\(token\) => requestPasswordReset\(email, token\)\)\)\)/);
  assert.match(source, /token\.current = \(await proveResetCode\(waiting\.id, code\)\)\.token;\s*keepWaiting\(null\);\s*setStep\("password"\)/);
  assert.match(source, /await completePasswordReset\(token\.current!, password\);[\s\S]{0,160}setStep\("done"\)/);
  for (const [, next] of source.matchAll(/setStep\("(\w+)"\)/g)) assert.ok(["code", "password", "done", "email"].includes(next));
  assert.equal(source.match(/setStep\("password"\)/g)?.length, 1);
  assert.equal(source.match(/setStep\("done"\)/g)?.length, 1);

  // It has to be true for an address without an account (FR-004): nothing here says that there is one.
  const { silent } = strings.auth.recover;
  assert.match(silent, /^لو الإيميل عليه حساب/);
  assert.ok(!/حسابك|بعتنا/.test(`${strings.auth.code.resetTitle} ${strings.auth.code.sentAgain} ${silent}`));
});

test("a server refusal of a long-enough password is not reported as a length problem", () => {
  const { passwordEasy, passwordShort, passwordLong } = strings.auth.common;
  assert.equal(new Set([passwordEasy, passwordShort, passwordLong]).size, 3);
  assert.ok(!/\d/.test(passwordEasy), "the sentence for a refused password speaks of its length");
  // The length is looked at first, so what the server refuses afterwards is something else.
  for (const surface of ["components/auth/signup-form.tsx", "components/auth/reset-form.tsx"]) {
    const source = readFrontend(surface);
    assert.ok(source.indexOf("passwordMistake(") > 0 && source.includes("strings.auth.common.passwordEasy"), surface);
  }
  assert.equal(passwordMistake("frt9xqz"), passwordShort);
  assert.equal(passwordMistake("frt9xqzm"), null);
  assert.equal(passwordMistake("x".repeat(passwordMaximum + 1)), passwordLong);
});
