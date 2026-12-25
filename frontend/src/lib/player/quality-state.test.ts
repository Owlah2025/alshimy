import assert from "node:assert/strict";
import { test } from "node:test";
import { appleAddress, hlsLevel, qualityChoices, shownQuality } from "./quality-state";

const level = (lines: number) => ({ lines, url: `https://media.example/film/${lines}p/playlist.m3u8` });
const film = { url: "https://media.example/film/master.m3u8", levels: [level(720), level(480)] };
const small = { ...film, levels: [level(480)] };
/** hls.js sorts by the size of the picture, the smallest first. */
const loaded = [level(480).url, level(720).url];

test("a film offers «تلقائي» and its own levels", () => {
  assert.deepEqual(qualityChoices(film.levels), ["auto", 720, 480]);
});

test("one level leaves nothing to choose, whatever the device remembers", () => {
  assert.deepEqual(qualityChoices(small.levels), []);
  for (const chosen of ["auto", 480, 720] as const) {
    assert.equal(shownQuality(chosen, small.levels), "auto");
    assert.equal(appleAddress(small, chosen), small.url);
    assert.equal(hlsLevel(small, chosen, [level(480).url]), -1);
  }
});

test("the choice is shown and followed", () => {
  assert.equal(shownQuality("auto", film.levels), "auto");
  assert.equal(shownQuality(480, film.levels), 480);
  assert.equal(hlsLevel(film, 480, loaded), 0);
  assert.equal(hlsLevel(film, 720, loaded), 1);
  assert.equal(hlsLevel(film, "auto", loaded), -1);
});

test("the choice is shown before hls.js knows the levels, and hls.js chooses itself until then", () => {
  assert.equal(shownQuality(480, film.levels), 480);
  assert.equal(hlsLevel(film, 480, []), -1);
});

test("a remembered choice that this film does not have is «تلقائي»", () => {
  assert.equal(shownQuality(1080, film.levels), "auto");
  assert.equal(hlsLevel(film, 1080, loaded), -1);
  assert.equal(appleAddress(film, 1080), film.url);
});

test("Apple's player gets the list of the level, and the whole list for «تلقائي»", () => {
  assert.equal(appleAddress(film, 480), level(480).url);
  assert.equal(appleAddress(film, 720), level(720).url);
  assert.equal(appleAddress(film, "auto"), film.url);
});
