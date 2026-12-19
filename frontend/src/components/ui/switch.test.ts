import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

function source(): string {
  const root = process.cwd().endsWith("/frontend") ? process.cwd() : path.join(process.cwd(), "frontend");
  return fs.readFileSync(path.join(root, "src/components/ui/switch.tsx"), "utf8");
}

test("the switch is announced as a switch and says whether it is on", () => {
  const code = source();
  assert.ok(code.includes('role="switch"'), "the switch has no switch role");
  assert.ok(code.includes("aria-checked={on}"), "the switch does not expose its state");
  assert.ok(code.includes('type="button"'), "the switch would submit its form");
});

test("the switch has the prototype's geometry and its own colour tokens", () => {
  const code = source();
  for (const name of ["h-[30px]", "w-[50px]", "size-6", "top-[3px]", "bg-switch-on", "bg-switch-off"]) {
    assert.ok(code.includes(name), `the switch lost ${name}`);
  }
});

test("the knob moves along the inline axis, so it sits on the left when on in RTL", () => {
  const code = source();
  assert.ok(/on \? "start-\[23px\]" : "start-\[3px\]"/.test(code), "the knob is not placed by inline start");
  assert.ok(!/\b(left|right)-\[/.test(code), "the knob is placed with a physical side");
});
