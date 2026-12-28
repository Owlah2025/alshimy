import assert from "node:assert/strict";
import { test } from "node:test";
import { countPlay } from "./plays";

test("a lesson is counted once while the page is open, without a word about who plays it", async () => {
  const originalFetch = globalThis.fetch;
  const sent: { url: string; init?: RequestInit }[] = [];
  // Nobody answers, and the player hears nothing of it.
  globalThis.fetch = async (input, init) => {
    sent.push({ url: String(input), init });
    throw new TypeError("Failed to fetch");
  };
  try {
    countPlay("lesson-1");
    countPlay("lesson-1");
    countPlay("lesson-2");
    await new Promise((resolve) => setTimeout(resolve, 0));
  } finally {
    globalThis.fetch = originalFetch;
  }
  assert.deepEqual(sent.map(({ url, init }) => [init?.method, url, init?.body]), [
    ["POST", "/api/v1/plays", '{"item_id":"lesson-1"}'],
    ["POST", "/api/v1/plays", '{"item_id":"lesson-2"}'],
  ]);
  for (const { init } of sent) {
    assert.equal(init?.credentials, "omit");
    // A press on a link right after the first sound does not lose it.
    assert.equal(init?.keepalive, true);
  }
});
