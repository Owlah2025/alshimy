import assert from "node:assert/strict";
import test from "node:test";

import { formatBytes, formatDuration } from "./size";

test("sizes and durations read as in the AdminContent artboard", () => {
  assert.equal(formatBytes(900), "900 بايت");
  assert.equal(formatBytes(24_000), "23.4 كيلو");
  assert.equal(formatBytes(1024 * 1024), "1 ميجا");
  assert.equal(formatBytes(1.1 * 1024 ** 3), "1.1 جيجا");
  assert.equal(formatDuration(3), "0:03");
  assert.equal(formatDuration(183), "3:03");
  assert.equal(formatDuration(3723), "1:02:03");
});
