import assert from "node:assert/strict";
import { test } from "node:test";
import { siteConfig } from "../../config/site";
import type { PublicItem, SeriesHeader } from "@/lib/api/public-types";
import { breadcrumbData, jsonLd, recordingData, seriesData } from "./json-ld";
import { DEFAULT_IMAGE, excerpt, listPath, pageMetadata } from "./metadata";

const lesson: PublicItem = {
  id: "1",
  title: "الحديث الثالث",
  description: "",
  recorded_at: "2026-03-12",
  duration_sec: 2535,
  video: { source: "youtube", youtube_id: "abcdefghijk" },
  audio: { url: "https://media.test/3.mp3", content_type: "audio/mpeg", size_bytes: 1 },
  attachments: [],
  share_image_url: null,
  updated_at: "2026-03-12T00:00:00Z",
};

test("a description is one line, cut between two words", () => {
  assert.equal(excerpt("  سطر\n\nوسطر  "), "سطر وسطر");
  const cut = excerpt("كلمة ".repeat(60));
  assert.ok(cut.length <= 161, String(cut.length));
  assert.ok(cut.endsWith("كلمة…"), cut);
  assert.equal(excerpt("س".repeat(300)), `${"س".repeat(160)}…`);
});

test("a page says its title, its one address and a picture", () => {
  const meta = pageMetadata(siteConfig, { title: "الحديث الثالث", path: "/series/x/3", description: "شرح", image: "https://media.test/c.jpg" });
  assert.equal(meta.alternates?.canonical, `${siteConfig.url}/series/x/3`);
  assert.equal(meta.description, "شرح");
  assert.deepEqual(meta.openGraph?.images, [{ url: "https://media.test/c.jpg" }]);
  assert.deepEqual(meta.twitter?.images, meta.openGraph?.images);
});

test("another page of a list has its own address, and a filtered view has the list's", () => {
  assert.equal(listPath("/series", "2", undefined), "/series?page=2");
  assert.equal(listPath("/series", undefined, undefined), "/series");
  assert.equal(listPath("/series", "2", "فقه"), "/series");
  assert.equal(listPath("/series", "two", undefined), "/series");
});

// The API gives no picture when the cover is over 600 KB, which WhatsApp would drop.
test("without a picture of its own, a page has the site's", () => {
  const meta = pageMetadata(siteConfig, { title: "س", path: "/", image: null });
  assert.deepEqual(meta.openGraph?.images, [DEFAULT_IMAGE]);
});

test("an empty field adds nothing", () => {
  const site = { ...siteConfig, mosqueLine: "" };
  const meta = pageMetadata(site, { title: "س", path: "/x", description: " \n " });
  assert.equal(meta.description, undefined);
  assert.equal(meta.openGraph?.description, undefined);

  const series = { title: "س", description: "", category: { name: "حديث", slug: "حديث" } } as SeriesHeader;
  assert.ok(!jsonLd(seriesData(siteConfig, series, "/series/x")).includes("description"));
  const unmeasured = jsonLd(recordingData(siteConfig, { ...lesson, duration_sec: null })!);
  assert.ok(!unmeasured.includes("duration"), unmeasured);
});

test("a title cannot end the script it is written in", () => {
  const text = jsonLd(recordingData(siteConfig, { ...lesson, title: "</script><script>alert(1)" })!);
  assert.ok(!text.includes("<"), text);
  assert.equal((JSON.parse(text) as { name: string }).name, "</script><script>alert(1)");
});

test("a lesson is a video, else a sound, else nothing", () => {
  const video = recordingData(siteConfig, lesson)!;
  assert.deepEqual([video["@type"], video.duration, video.uploadDate], ["VideoObject", "PT2535S", "2026-03-12"]);
  assert.equal(video.thumbnailUrl, `${siteConfig.url}${DEFAULT_IMAGE.url}`);
  const sound = recordingData(siteConfig, { ...lesson, video: null })!;
  assert.deepEqual([sound["@type"], sound.contentUrl], ["AudioObject", "https://media.test/3.mp3"]);
  assert.equal(recordingData(siteConfig, { ...lesson, video: null, audio: null }), null);
});

test("a film of ours has its own address and its own length, not those of a sound file by hand", () => {
  const url = "https://media.test/media/1/hls/abc/master.m3u8";
  const film: PublicItem["video"] = { source: "own", url, levels: [], duration_sec: 2400, sound_is_from_video: false };
  const video = recordingData(siteConfig, { ...lesson, video: film })!;
  assert.deepEqual([video["@type"], video.contentUrl, video.duration, video.embedUrl], ["VideoObject", url, "PT2400S", undefined]);
  assert.equal(video.thumbnailUrl, `${siteConfig.url}${DEFAULT_IMAGE.url}`);
});

test("the way to a page is numbered", () => {
  const { itemListElement } = breadcrumbData([
    { name: "السلاسل العلمية", path: "/series" },
    { name: "س", path: "/series/x" },
  ]) as unknown as { itemListElement: { position: number; item: string }[] };
  assert.deepEqual(
    itemListElement.map(({ position, item }) => [position, item]),
    [
      [1, `${siteConfig.url}/series`],
      [2, `${siteConfig.url}/series/x`],
    ],
  );
});
