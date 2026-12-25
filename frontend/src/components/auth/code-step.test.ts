import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

import { safeReturnTo } from "../../lib/identity/return-to";

function readSource(relative: string): string {
  const root = process.cwd().endsWith("/frontend") ? process.cwd() : path.join(process.cwd(), "frontend");
  return fs.readFileSync(path.join(root, "src", relative), "utf8");
}

/** Without its comments: what the code does, and not what it says about itself. */
const executable = (relative: string) =>
  readSource(relative)
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/(^|[^:])\/\/.*$/gm, "$1");

const step = () => executable("components/auth/code-step.tsx");
const signup = () => executable("components/auth/signup-form.tsx");
const reset = () => executable("components/auth/reset-form.tsx");

test("the step with the code never asks for the address again", () => {
  // Being asked for an address one step after typing it is what the challenge exists to remove.
  assert.ok(!/type="email"|autoComplete="email"|EmailField/.test(step()), "the step with the code has a field for an address");
  assert.match(step(), /data-testid="code-masked"/);
  assert.match(step(), /\{waiting\.masked\}/);
});

test("the code field is one accessible input, not six unlabelled boxes", () => {
  const source = step();
  assert.equal(source.match(/<input\b/g)?.length, 1);
  assert.match(source, /inputMode="numeric"/);
  assert.match(source, /autoComplete="one-time-code"/);
  assert.match(source, /<label htmlFor="code"/);
  assert.match(source, /aria-invalid=\{said \? true : undefined\}/);
  // The boxes are a drawing of what stands in it.
  assert.match(source, /<div aria-hidden className="grid grid-cols-6/);
  // «482 913», «code: 482913» and Arabic digits are read out of a paste, and nothing cuts the paste before that.
  assert.match(source, /const digits = digitsOf\(typed\)/);
  assert.ok(!/maxLength/.test(source), "a pasted code with a space loses its last digit");
  assert.match(source, /<form[\s\S]{0,120}onSubmit=/);
  assert.match(source, /type="submit"/);
});

test("the countdown is driven by the server's own time", () => {
  const source = step();
  assert.match(source, /secondsUntil\(waiting\.resendAt, serverNow\(\)\)/);
  assert.ok(!/Date\.now\(\)/.test(source), "the clock of the device decides");
  assert.match(source, /window\.setInterval\(tick, 1000\)/);
  assert.match(source, /window\.clearInterval\(timer\)/);
  assert.match(source, /data-testid="code-wait"/);
  // The button exists only when the server will take the press.
  assert.match(source, /wait > 0 \?/);
});

test("a proven code signs in without asking for the password again, and the code is dropped", () => {
  assert.ok(!/PasswordInput|type="password"/.test(step()), "the step with the code asks for a password");
  assert.match(signup(), /const session = await proveSignUpCode\(waiting\.id, code\);\s*forgetCode\("signup"\);\s*enterSession\(session\);/);
  // Nobody is signed in by a new password (FR-006).
  assert.ok(!/enterSession|setSession/.test(reset()), "a new password signs somebody in");
});

test("one press at a time: a try costs one of five, and a code one of the day's", () => {
  const source = step();
  assert.match(source, /React\.useRef\(onePress\(\)\)/);
  assert.equal(source.match(/press\.current\(async \(\) => \{/g)?.length, 2, "proving and asking again share one guard");
  assert.equal(source.match(/await prove\(|await askForAnotherCode\(/g)?.length, 2);
  // The sixth digit sends by itself once for each code.
  assert.match(source, /!sentItself\.current/);
});

test("the place somebody came from survives the whole way, checked at each step", () => {
  for (const source of [signup(), reset(), executable("components/auth/login-form.tsx"), executable("components/auth/password-change-form.tsx")]) {
    assert.match(source, /const returnTo = useReturnTo\(\)/);
    assert.ok(!/get\("returnTo"\)/.test(source), "a page takes the address as it is");
  }
  assert.match(executable("lib/identity/use-return-to.ts"), /safeReturnTo\(usePageSearch\(\)\.get\("returnTo"\)\)/);
  assert.equal(safeReturnTo("/exams/x?from=1"), "/exams/x?from=1");
  assert.equal(safeReturnTo("https://evil.example"), null);
  assert.equal(safeReturnTo("/auth/reset"), null);
});

test("neither the code nor the right to change a password reaches an address, a store or a log", () => {
  for (const source of [step(), signup(), reset()]) {
    assert.ok(!/localStorage|sessionStorage|console\.|history\.|router\.(push|replace)|location/.test(source));
  }
  // What is kept for a reload names the form and nothing else.
  const kept = executable("lib/identity/email-code.ts");
  const stored = kept.slice(kept.indexOf("export type PendingCode"), kept.indexOf("export function pendingCode"));
  assert.deepEqual([...stored.matchAll(/^\s*(\w+)\??:/gm)].map(([, name]) => name), ["id", "masked", "expiresAt", "resendAt", "left"]);
  assert.match(reset(), /const token = React\.useRef<string \| null>\(null\)/);
});
