import assert from "node:assert/strict";
import { test } from "node:test";
import { ownPath } from "./own-path";

test("an address of this site becomes its path, and any other one stays", () => {
  const origin = "https://site.example";
  for (const [link, want] of [
    ["https://site.example/series/a?page=2#top", "/series/a?page=2#top"],
    [" https://site.example/series ", "/series"],
    ["https://site.example/", "/"],
    ["https://site.example", "/"],
    ["/series", "/series"],
    ["https://site.example.org/series", "https://site.example.org/series"],
    ["http://site.example/series", "http://site.example/series"],
    // Refused by the server, as when it is typed.
    ["https://site.example//example.org", "//example.org"],
  ]) {
    assert.equal(ownPath(link, origin), want);
  }
});
