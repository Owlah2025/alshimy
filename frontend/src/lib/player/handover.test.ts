import assert from "node:assert/strict";
import { test } from "node:test";
import { goOnFrom, handOver } from "./handover";
import { initialPlayer, reducePlayer, type PlayerState, type PlayerStatus } from "./machine";

const track = (id: string, url: string) => ({ id, url, duration: 2400 });
const film = (status: PlayerStatus, position: number): PlayerState => ({ ...initialPlayer, track: track("lesson", "master.m3u8"), duration: 2400, status, position });
const own = { id: "lesson", duration: 2400, oneRecording: true };

test("the sound of the film goes on at its second, and plays when the film played", () => {
  assert.deepEqual(handOver(film("playing", 750.4), own), { place: 750.4, play: true });
  assert.deepEqual(handOver(film("loading", 750.4), own), { place: 750.4, play: true });
  assert.deepEqual(handOver(film("paused", 750.4), own), { place: 750.4, play: false });
  assert.deepEqual(handOver(film("error", 750.4), own), { place: 750.4, play: false });
  // A sound is a moment shorter than its film.
  assert.equal(handOver(film("playing", 2399.9), { ...own, duration: 2399 }).place, 2399);
});

test("a sound file by hand keeps its own place, and plays when the film played", () => {
  assert.deepEqual(handOver(film("playing", 750), { ...own, oneRecording: false }), { place: null, play: true });
  assert.deepEqual(handOver(film("paused", 750), { ...own, oneRecording: false }), { place: null, play: false });
});

test("a film that was not opened, and the film of another lesson, hand over nothing", () => {
  assert.deepEqual(handOver(initialPlayer, own), { place: null, play: false });
  assert.deepEqual(handOver(film("playing", 750), { ...own, id: "another" }), { place: null, play: false });
});

test("a film goes on where its own sound is in the player, up to its last second", () => {
  const sound = (status: PlayerStatus, position: number, resumeFrom: number | null = null) => ({ ...film(status, position), resumeFrom });
  assert.equal(goOnFrom(sound("playing", 2390.5), own), 2390.5);
  assert.equal(goOnFrom(sound("paused", 750.4), own), 750.4);
  // Heard to its end, or only held since the last visit: the memory decides.
  assert.equal(goOnFrom(sound("ended", 2400), own), null);
  assert.equal(goOnFrom(sound("paused", 2400), own), null);
  assert.equal(goOnFrom(sound("paused", 750, 750), own), null);
  assert.equal(goOnFrom(sound("paused", 0), own), null);
  // A file by hand, another lesson, nothing.
  assert.equal(goOnFrom(sound("playing", 750), { ...own, oneRecording: false }), null);
  assert.equal(goOnFrom(sound("playing", 750), { ...own, id: "another" }), null);
  assert.equal(goOnFrom(initialPlayer, own), null);
});

test("a lesson that the player already holds has to be moved: a second load changes nothing", () => {
  const sound = track("lesson", "sound.mp3");
  const held = reducePlayer(initialPlayer as PlayerState, { type: "load", track: sound, position: 300 });
  assert.equal(reducePlayer(held, { type: "load", track: sound, position: 750 }), held);
  assert.equal(reducePlayer(held, { type: "seek", position: 750 }).position, 750);
});
