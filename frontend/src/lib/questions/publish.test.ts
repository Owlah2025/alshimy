import assert from "node:assert/strict";
import { test } from "node:test";
import type { Finding } from "../api/admin-questions";
import { ProblemError } from "../api/problem";
import { strings } from "../strings";
import { allFindings, findingsOf, isPublishedAs, standing, withoutFinding, wordingErrors, wordingOf, wordingToSend } from "./publish";

const words = strings.desk.publish;
const fields = (title: string, body = "") => ({ title, body, category: undefined });
const name = (where: Finding["where"], text: string): Finding => ({ where, kind: "name", text });

test("the title is empty until an admin wrote one, and never the asker's text", () => {
  assert.deepEqual(wordingOf({ publication: null }), fields(""));
  const publication = { number: 4, title: "سؤال منشور", body: "أطول", published_at: null, published_by: null, featured: false };
  assert.deepEqual(wordingOf({ publication }), fields("سؤال منشور", "أطول"));
});

test("the علم is the question's until another one is chosen here", () => {
  const question = { category: { id: "c", name: "فقه" } };
  assert.equal(wordingToSend(fields("x"), question).category_id, "c");
  assert.equal(wordingToSend(fields("x"), { category: null }).category_id, null);
  assert.equal(wordingToSend({ ...fields("x"), category: null }, question).category_id, null);
  assert.equal(wordingToSend({ ...fields("x"), category: "d" }, question).category_id, "d");
});

test("a title of 5 to 150 letters, a text of up to 1500, and the box", () => {
  assert.deepEqual(wordingErrors(fields("سؤال منشور"), true), {});
  assert.deepEqual(wordingErrors(fields(" \n "), false), { title: words.titleMissing, reviewed: words.reviewedMissing });
  assert.deepEqual(wordingErrors(fields("سؤال"), true), { title: words.titleShort });
  assert.deepEqual(wordingErrors(fields("س".repeat(150), "س".repeat(1500)), true), {});
  assert.deepEqual(wordingErrors(fields("س".repeat(151), "س".repeat(1501)), true), { title: words.titleLong, body: words.bodyLong });
});

test("a question that is on the site with these words was published by this press", () => {
  const publication = { number: 4, title: "سؤال منشور", body: "سطر\nتاني", published_at: "2026-12-28T10:00:00Z", published_by: "أ", featured: false };
  const question = { published: true, publication, category: { id: "c", name: "فقه" } };
  const wording = { title: " سؤال \n منشور ", body: "سطر\r\nتاني ", category_id: "c" };
  assert.equal(isPublishedAs(question, wording), true);
  assert.equal(isPublishedAs({ ...question, published: false }, wording), false);
  assert.equal(isPublishedAs({ ...question, category: null }, wording), false);
  assert.equal(isPublishedAs(question, { ...wording, title: "سؤال تاني" }), false);
  assert.equal(isPublishedAs(question, { ...wording, body: "" }), false);
});

test("only the refusal for what was found has places", () => {
  const refusal = (code: string, findings?: Finding[]) => new ProblemError({ type: "", title: "", status: 422, code, findings });
  assert.deepEqual(findingsOf(refusal("PERSONAL_DETAILS_FOUND", [name("title", "سائل")])), [name("title", "سائل")]);
  assert.equal(findingsOf(refusal("NOT_REVIEWED")), null);
  assert.equal(findingsOf(new Error("no connection")), null);
});

test("what was seen stays, and a new place comes to it once", () => {
  const seen = [name("title", "سائل")];
  assert.deepEqual(allFindings(seen, [name("title", "سائل"), name("body", "سائل")]), [name("title", "سائل"), name("body", "سائل")]);
});

test("a place is there while its text is, as a word of its own", () => {
  const found = [name("title", "علي"), name("body", "لعلي"), name("answer", "علي")];
  assert.deepEqual(standing(found, { title: "سؤال علي", body: "لعلي" }), found);
  assert.deepEqual(standing(found, { title: "الصلاة عليه", body: "لعلي." }), found.slice(1));
  assert.deepEqual(standing(found, { title: "", body: "" }), found.slice(2));
  assert.equal(standing([{ where: "body", kind: "link", text: "https://example.com/a?b=(c)" }], { title: "", body: "شوف https://example.com/a?b=(c) كده" }).length, 1);
});

test("what is taken out leaves the rest as it was written", () => {
  assert.equal(withoutFinding("سؤال علي عن عليه وعلي", "علي"), "سؤال عن عليه وعلي");
  assert.equal(withoutFinding("كلمني على 0100 123 4567، شكرا", "0100 123 4567"), "كلمني على، شكرا");
  assert.equal(withoutFinding("علي\nسطر علي\nعلي سطر علي؟", "علي"), "\nسطر\nسطر؟");
  assert.equal(withoutFinding("a+b@example.com", "a+b@example.com"), "");
});
