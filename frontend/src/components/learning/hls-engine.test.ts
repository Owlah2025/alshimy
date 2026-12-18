import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { chooseHLSEngine, isAppleWebKit } from "../media/hls-engine";

function frontendRoot(): string {
  return process.cwd().endsWith("/frontend") ? process.cwd() : join(process.cwd(), "frontend");
}

function shipped(relativePath: string): string {
  return readFileSync(join(frontendRoot(), relativePath), "utf8");
}

const SAFARI = "Apple Computer, Inc.";
const CHROME = "Google Inc.";

test("Apple WebKit plays HLS natively even when hls.js reports support", () => {
  // iPadOS 17.1+ and macOS Safari expose ManagedMediaSource, so hls.js says yes there too.
  assert.equal(chooseHLSEngine({ hlsJS: true, nativeHLS: true, appleWebKit: true }), "native");
  assert.equal(chooseHLSEngine({ hlsJS: false, nativeHLS: true, appleWebKit: true }), "native");
});

test("an Apple WebKit browser without native HLS still falls back to hls.js", () => {
  assert.equal(chooseHLSEngine({ hlsJS: true, nativeHLS: false, appleWebKit: true }), "hls.js");
});

test("every other browser keeps hls.js first, even if it also claims native HLS", () => {
  assert.equal(chooseHLSEngine({ hlsJS: true, nativeHLS: true, appleWebKit: false }), "hls.js");
  assert.equal(chooseHLSEngine({ hlsJS: true, nativeHLS: false, appleWebKit: false }), "hls.js");
  assert.equal(chooseHLSEngine({ hlsJS: false, nativeHLS: true, appleWebKit: false }), "native");
  assert.equal(chooseHLSEngine({ hlsJS: false, nativeHLS: false, appleWebKit: false }), "none");
});

test("Apple WebKit is recognised by vendor, so iPadOS's desktop user agent cannot hide it", () => {
  assert.equal(isAppleWebKit({ vendor: SAFARI }), true);
  assert.equal(isAppleWebKit({ vendor: CHROME }), false);
  assert.equal(isAppleWebKit({ vendor: "" }), false);
  assert.equal(isAppleWebKit({}), false);
  assert.equal(isAppleWebKit(null), false);
});

test("both protected players choose their engine through the shared decision", () => {
  for (const file of ["components/learning/lesson-player.tsx", "components/media/protected-hls-player.tsx"]) {
    const source = shipped(join("src", file));
    assert.match(source, /chooseHLSEngine\(\{/, `${file} does not use chooseHLSEngine`);
    assert.match(source, /isAppleWebKit\(navigator\)/, `${file} does not detect Apple WebKit`);
    assert.doesNotMatch(source, /if \(Hls\.isSupported\(\)\)/, `${file} still lets hls.js win on Apple WebKit`);
  }
});

test("only `waiting` raises the buffering spinner; `stalled` is a network signal, not a stall", () => {
  const source = shipped("src/components/learning/lesson-player.tsx");
  assert.match(source, /const waitingEvents = \["waiting"\];/);
});
