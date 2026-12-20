import assert from "node:assert/strict";
import { test } from "node:test";
import { styleguideEnabled } from "./styleguide";

test("the styleguide is hidden whenever APP_ENV is production", () => {
  assert.equal(styleguideEnabled({ APP_ENV: "production", NODE_ENV: "production" }), false);
  assert.equal(styleguideEnabled({ APP_ENV: "production", NODE_ENV: "development" }), false);
});

test("the styleguide is shown in development", () => {
  assert.equal(styleguideEnabled({ APP_ENV: "development", NODE_ENV: "production" }), true);
  assert.equal(styleguideEnabled({ NODE_ENV: "development" }), true);
});

test("a production build with no APP_ENV hides the styleguide", () => {
  assert.equal(styleguideEnabled({ NODE_ENV: "production" }), false);
  assert.equal(styleguideEnabled({ APP_ENV: "staging", NODE_ENV: "production" }), false);
});
