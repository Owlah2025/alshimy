import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { chooseHLSEngine, isAppleWebKit } from "./hls-engine";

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

test("the player chooses its engine through the shared decision", () => {
  const file = "components/media/hls-player.tsx";
  const source = shipped(join("src", file));
  assert.match(source, /chooseHLSEngine\(\{/, `${file} does not use chooseHLSEngine`);
  assert.match(source, /isAppleWebKit\(navigator\)/, `${file} does not detect Apple WebKit`);
  assert.doesNotMatch(source, /if \(Hls\.isSupported\(\)\)/, `${file} still lets hls.js win on Apple WebKit`);
});

test("the player is unprotected: no playback token, watermark or download blocking (BR-C6)", () => {
  // Comments explain what the player deliberately does not do; only the code is checked.
  const code = shipped("src/components/media/hls-player.tsx")
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/(^|[^:])\/\/.*$/gm, "$1");
  assert.doesNotMatch(code, /nodownload|watermark|playback[-_ ]?token|onContextMenu/i);
});
