import assert from "node:assert/strict";
import test from "node:test";

import type { Item, OwnVideo, VideoUpload } from "../api/content";
import type { FilmJob } from "./film-queue";
import { filmView, followSource, takesThePlace, wasEnded, withFilm } from "./film-view";
import { UploadError } from "./upload";

const upload = (status: VideoUpload["status"], change: Partial<VideoUpload> = {}): VideoUpload => ({
  asset_id: "film", filename: "a.mp4", size_bytes: 100, status, percent: null, before: null, reason: null, retryable: false, mine: true, resume: null, url: null, ...change,
});
const job = (status: FilmJob["status"], change: Partial<FilmJob> = {}): FilmJob => ({
  itemID: "a", href: "/", name: "a.mp4", size: 100, status, sentBytes: 42, assetID: "film", error: null, ...change,
});
const item = (film: VideoUpload | null, own: string | null = null) => ({ video_upload: film, own_video: own ? ({ asset_id: own } as OwnVideo) : null });
const kind = (...given: Parameters<typeof filmView>) => filmView(...given).kind;

test("without anything sent from here, the server's word counts", () => {
  assert.equal(kind(null, null), "none");
  assert.equal(kind(item(null, "film"), null), "none");
  // It may say "uploading" for ten minutes after a browser was closed: this one has no file at hand.
  for (const status of ["uploading", "stopped"] as const) {
    assert.equal(kind(item(upload(status)), null), "away");
    assert.equal(kind(item(upload(status, { mine: false })), null), "theirs");
  }
  assert.equal(kind(item(upload("checking")), null), "checking");
  assert.deepEqual(filmView(item(upload("waiting", { before: 2 })), null), { overtaken: false, kind: "waiting", before: 2 });
  assert.deepEqual(filmView(item(upload("preparing", { percent: 64 })), null), { overtaken: false, kind: "preparing", percent: 64 });
  assert.equal(kind(item(upload("no_sound")), null), "no_sound");
  assert.equal(kind(item(upload("failed")), null), "failed");
});

test("while this browser sends, it knows more than the server", () => {
  assert.equal(kind(item(null), job("queued", { assetID: null })), "queued");
  assert.deepEqual(filmView(item(upload("uploading")), job("sending")), { overtaken: false, kind: "sending", fraction: 0.42 });
  assert.equal(kind(item(upload("uploading")), job("stopped")), "stopped");
  // The page has not read its lesson again yet: an earlier film, or none.
  assert.equal(kind(item(upload("failed", { asset_id: "before", mine: false })), job("sending")), "sending");
  assert.equal(kind(item(null), job("sending")), "sending");
});

test("after the last byte nothing goes back to «بيترفع»", () => {
  assert.equal(kind(item(null), job("sent")), "checking");
  assert.equal(kind(item(upload("uploading")), job("sent")), "checking");
  assert.equal(kind(item(upload("preparing", { percent: 3 })), job("sent")), "preparing");
  assert.equal(kind(item(null, "film"), job("sent")), "none", "it is in its lesson already");
});

test("an upload that ended says why, and a newer one of another admin is shown", () => {
  const ended = new UploadError("ENDED");
  assert.equal(wasEnded(ended), true);
  assert.equal(wasEnded(new UploadError("INTERRUPTED")), false);
  const alone = filmView(item(null), job("failed", { error: ended }));
  assert.deepEqual(alone, { overtaken: false, kind: "refused", error: ended });
  assert.equal(kind(item(upload("failed", { reason: "BYTES_DIFFER" })), job("failed")), "failed", "the server knows the reason");
  for (const status of ["failed", "stopped", "sending"] as const) {
    const view = filmView(item(upload("preparing", { asset_id: "newer", mine: false, percent: 5 })), job(status, { error: ended }));
    assert.deepEqual(view, { overtaken: true, kind: "preparing", percent: 5 }, status);
  }
});

test("only a film that arrives by itself takes the place of what is shown", () => {
  const taking = (film: VideoUpload | null, sent: FilmJob | null = null) => takesThePlace(filmView(item(film), sent));
  assert.equal(taking(null), false);
  assert.equal(taking(upload("failed")), false);
  assert.equal(taking(upload("no_sound")), false);
  assert.equal(taking(upload("waiting")), true);
  assert.equal(taking(null, job("queued", { assetID: null })), true);
});

test("a lesson takes over its film and nothing else", () => {
  const shown = { id: "a", title: "كما قرأته الصفحة", version: 3, state: "published", video_source: "youtube", youtube_url: "https://youtu.be/x", review_reason: "video_gone", video_upload: upload("preparing"), own_video: null, sound: null } as unknown as Item;
  const fresh = { ...shown, title: "غيّره مشرف تاني", version: 4, state: "hidden", video_source: "r2", youtube_url: null, previous_youtube_url: "https://youtu.be/x", review_reason: null, video_upload: null, own_video: { asset_id: "film" } as OwnVideo, sound: "video" } as Item;
  const taken = withFilm(shown, fresh);
  assert.deepEqual([taken.title, taken.version, taken.state], ["كما قرأته الصفحة", 3, "published"]);
  assert.deepEqual([taken.video_source, taken.own_video?.asset_id, taken.video_upload, taken.sound, taken.review_reason], ["r2", "film", null, "video", null]);
});

test("an open form follows the source unless the admin changed it or its link", () => {
  const before = { source: "youtube", youtubeURL: "https://youtu.be/a" } as const;
  const now = { source: "r2", youtubeURL: "" } as const;
  assert.deepEqual(followSource({ ...before, title: "x" }, before, now), { ...now, title: "x" });
  const link = { source: "youtube", youtubeURL: "https://youtu.be/b" } as const;
  assert.deepEqual(followSource(link, before, now), link);
  const none = { source: "none", youtubeURL: "https://youtu.be/a" } as const;
  assert.deepEqual(followSource(none, before, now), none);
});
