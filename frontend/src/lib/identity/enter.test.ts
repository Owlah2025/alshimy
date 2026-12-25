import assert from "node:assert/strict";
import test from "node:test";

import { enter } from "./enter";

test("the panel is loaded, so that the browser asks before Back leaves it; the site is a step", () => {
  const went = (destination: string) => {
    const seen: string[] = [];
    enter(destination, { push: (href) => seen.push(`step ${href}`) }, (href) => seen.push(`load ${href}`));
    return seen;
  };
  assert.deepEqual(went("/admin"), ["load /admin"]);
  assert.deepEqual(went("/admin/series/1?lesson=2"), ["load /admin/series/1?lesson=2"]);
  assert.deepEqual(went("/admin?tab=1"), ["load /admin?tab=1"]);
  assert.deepEqual(went("/"), ["step /"]);
  assert.deepEqual(went("/auth/change-password?returnTo=%2Fadmin"), ["step /auth/change-password?returnTo=%2Fadmin"]);
});
