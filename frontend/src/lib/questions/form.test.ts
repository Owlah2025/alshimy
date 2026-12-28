import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { ProblemError, type ApiProblem } from "../api/problem";
import { HumanCheckError } from "../identity/human-check";
import { strings } from "../strings";
import { DETAILS_DAYS, pressOf, questionLength, refusalOf, similarText, trackAddress, wrongFields, type AskFields } from "./form";

const words = strings.public.ask;
const filled: AskFields = { email: "asker@example.com", name: "", category: "", body: "سؤال تجريبي للاختبار", channel: "email" };

test("a question is counted as the server counts it", () => {
  assert.equal(questionLength("سؤال تجريبي"), 11);
  assert.equal(questionLength("  سؤال\r\nتجريبي \n "), 11);
  assert.equal(questionLength("🌙🌙"), 2);
  assert.equal(questionLength("\u200Fسؤ\u200Dال\uFEFF\u0007"), 4);
  assert.equal(questionLength("ا\u2028ا\tا"), 5);
  assert.equal(questionLength(" \u00A0\u200F\n"), 0);
  // The mark over a letter is a character of its own, there and here.
  assert.equal(questionLength("سُؤال"), 5);
});

test("similar questions are looked for from ten characters, with the first three hundred", () => {
  assert.equal(similarText("سؤال صغير"), null);
  assert.equal(similarText("سؤال  \u200F     "), null);
  assert.equal(similarText(" سؤال تجريبي "), "سؤال تجريبي");
  assert.equal(similarText("🌙".repeat(301)), "🌙".repeat(300));
});

test("each wrong field gets its own sentence", () => {
  assert.deepEqual(wrongFields(filled), {});
  assert.deepEqual(wrongFields({ ...filled, email: "  ", body: "سؤال" }), { email: words.wrong.noEmail, body: words.wrong.short });
  assert.deepEqual(wrongFields({ ...filled, body: "ا".repeat(1501), name: "ا".repeat(81) }), { body: words.wrong.long, name: words.wrong.name });
  assert.deepEqual(wrongFields({ ...filled, body: "ا".repeat(15), name: "ا".repeat(80) }), {});
  assert.deepEqual(wrongFields({ ...filled, body: "ا".repeat(1500) }), {});
  for (const email of ["asker", "asker@example", "a b@example.com", "سائل@example.com", `${"a".repeat(250)}@example.com`]) {
    assert.deepEqual(wrongFields({ ...filled, email }), { email: words.wrong.email }, email);
  }
});

test("the same content is the same press, and any other is a new one", () => {
  let made = 0;
  const newID = () => `id-${++made}`;
  const first = pressOf(null, filled, newID);
  assert.equal(pressOf(first, { ...filled }, newID), first);
  assert.equal(pressOf(first, { ...filled, body: `${filled.body}؟` }, newID).id, "id-2");
  assert.equal(pressOf(first, { ...filled, channel: "telegram" }, newID).id, "id-3");
});

const problem = (code: string, more: Partial<ApiProblem> = {}) => new ProblemError({ type: "about:blank", title: "x", status: 409, code, ...more });

test("every refusal of the server has its words", () => {
  assert.deepEqual(refusalOf(problem("INTAKE_CLOSED", { message: "رسالة تجريبية" }), 2), { closed: "رسالة تجريبية" });
  assert.deepEqual(refusalOf(problem("INTAKE_CLOSED", { message: "" }), 2), { closed: "" });
  assert.deepEqual(refusalOf(problem("QUESTION_LIMIT_EMAIL", { limit: 3 }), 2), { limit: 3 });
  assert.deepEqual(refusalOf(problem("QUESTION_LIMIT_EMAIL"), 2), { limit: 2 });
  assert.deepEqual(refusalOf(problem("QUESTION_LIMIT_NETWORK"), 2), { says: words.network });
  assert.deepEqual(refusalOf(problem("RATE_LIMITED"), 2), { says: strings.auth.recover.limited });
  assert.deepEqual(refusalOf(problem("HUMAN_CHECK_FAILED"), 2), { says: strings.auth.humanCheck.failed });
  assert.deepEqual(refusalOf(new HumanCheckError("blocked"), 2), { says: strings.auth.humanCheck.blocked });
  for (const other of [problem("INTERNAL_ERROR"), problem("REQUEST_ID_REUSED"), new TypeError("Failed to fetch")]) {
    assert.deepEqual(refusalOf(other, 2), { says: strings.content.errors.connection });
  }
});

test("a refused field is named where the server says so", () => {
  const refused = (...pairs: [pointer: string, code: string][]) =>
    refusalOf(problem("VALIDATION_FAILED", { status: 422, errors: pairs.map(([pointer, code]) => ({ pointer, code })) }), 2);
  assert.deepEqual(refused(["#/email", "REQUIRED"], ["#/body", "TOO_SHORT"]), { fields: { email: words.wrong.noEmail, body: words.wrong.short } });
  assert.deepEqual(refused(["#/email", "INVALID_VALUE"], ["#/body", "TOO_LONG"]), { fields: { email: words.wrong.email, body: words.wrong.long } });
  assert.deepEqual(refused(["#/name", "TOO_LONG"], ["#/category_id", "UNKNOWN_REFERENCE"]), { fields: { name: words.wrong.name, category: words.wrong.category } });
  // The bot was switched off while the form was open.
  assert.deepEqual(refused(["#/channel", "INVALID_VALUE"]), { noTelegram: true });
  assert.deepEqual(refused(["#/request_id", "INVALID_VALUE"]), { says: strings.content.errors.connection });
});

test("the private link is in the path, and what is left stands after the #", () => {
  assert.equal(trackAddress({ code: "Q-7K3M9", track: "abc_-1", left_today: 1 }), "/ask/track/abc_-1#left=1");
});

test("«الخصوصية» promises the days that the server keeps", () => {
  const purge = readFileSync(join(process.cwd(), "../backend/internal/questions/purge.go"), "utf8");
  assert.equal(/^const DetailsDays = (\d+)$/m.exec(purge)?.[1], String(DETAILS_DAYS));
  assert.match(strings.public.privacy.asked.text(DETAILS_DAYS), /بعد 180 يومًا من الرد أو إغلاق السؤال/);
});
