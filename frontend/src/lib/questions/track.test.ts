import assert from "node:assert/strict";
import { test } from "node:test";
import type { Tracked } from "../api/questions";
import { answerSentence, arrivedWith, dayOf, isTrackToken, lessonLink, reachedSteps, wayOfAnswer } from "./track";

const question: Tracked = {
  code: "Q-7K3M9",
  status: "received",
  received_at: "2026-12-16T21:30:00Z",
  question: "سؤال تجريبي",
  category: null,
  channel: "email",
  telegram: null,
  close_reason: null,
  answer: null,
  delivery: null,
};
const answer = { answered_at: "2026-12-17T10:00:00Z", edited_at: null, text: "[نص رد الشيخ]", voice: null, lesson: null, lesson_gone: false };
/** Half past eleven in the evening in Cairo, the day of the question. */
const evening = new Date("2026-12-16T21:45:00Z");
const nextDay = new Date("2026-12-16T22:15:00Z");

test("only what could be a link is asked for", () => {
  assert.equal(isTrackToken("AbC_-0123456789012345678901234567890123456789"), true);
  for (const wrong of ["", "رابط", "%D8%B1", "a b", "a/b", undefined]) assert.equal(isTrackToken(wrong), false, String(wrong));
});

test("«سؤالك وصل» is said after sending, and what is left of the day only on that day", () => {
  assert.deepEqual(arrivedWith("#left=1", question, evening), { left: "سؤال واحد" });
  assert.deepEqual(arrivedWith("#left=2", question, evening), { left: "سؤالين" });
  assert.deepEqual(arrivedWith("#left=5", question, evening), { left: "5 أسئلة" });
  assert.deepEqual(arrivedWith("#left=0", question, evening), { left: null });
  // The page was kept open, or loaded anew, after midnight in Cairo.
  assert.deepEqual(arrivedWith("#left=1", question, nextDay), { left: null });
  for (const hash of ["", "#left=", "#left=x", "#left=1&", "#other"]) assert.equal(arrivedWith(hash, question, evening), null, hash);
  assert.equal(arrivedWith("#left=1", { ...question, status: "answered", answer }, evening), null);
  assert.equal(arrivedWith("#left=1", { ...question, status: "closed", close_reason: "unclear" }, evening), null);
});

test("a day has its year only when it is another year", () => {
  assert.equal(dayOf("2026-12-16T21:30:00Z", evening), "16 ديسمبر");
  // Half past midnight in Cairo is the next day.
  assert.equal(dayOf("2026-12-16T22:30:00Z", evening), "17 ديسمبر");
  assert.equal(dayOf("2025-12-16T21:30:00Z", evening), "16 ديسمبر 2025");
});

test("the steps go on with the question", () => {
  assert.equal(reachedSteps("received"), 1);
  assert.equal(reachedSteps("in_progress"), 2);
  assert.equal(reachedSteps("answered"), 3);
  assert.equal(reachedSteps("closed"), 3);
});

test("the answer comes on Telegram only when Start was pressed", () => {
  assert.equal(wayOfAnswer(question), "الإيميل");
  assert.equal(wayOfAnswer({ ...question, channel: "telegram", telegram: { linked: false, url: "https://t.me/x?start=y" } }), "الإيميل");
  assert.equal(wayOfAnswer({ ...question, channel: "telegram", telegram: { linked: true, url: null } }), "تليجرام");
});

test("one sentence says why there is no answer, or that it did not arrive", () => {
  assert.equal(answerSentence(question), "لسه مفيش رد. أول ما الرد يجهز هيوصلك على الإيميل، وهتلاقيه هنا كمان.");
  assert.match(answerSentence({ ...question, status: "closed", close_reason: "duplicate" }) ?? "", /^السؤال اتقفل: فيه سؤال زيه/);
  assert.match(answerSentence({ ...question, status: "closed", close_reason: "out_of_scope" }) ?? "", /^السؤال اتقفل: خارج/);
  assert.match(answerSentence({ ...question, status: "closed", close_reason: "unclear" }) ?? "", /^السؤال اتقفل: مش واضح/);

  const answered: Tracked = { ...question, status: "answered", answer };
  assert.equal(answerSentence(answered), null);
  assert.equal(answerSentence({ ...answered, delivery: { channel: "email", state: "waiting" } }), null);
  assert.equal(answerSentence({ ...answered, delivery: { channel: "email", state: "sent" } }), null);
  assert.equal(answerSentence({ ...answered, delivery: { channel: "email", state: "failed" } }), "الرد هنا. ماقدرناش نوصّله على الإيميل.");
  assert.equal(answerSentence({ ...answered, delivery: { channel: "telegram", state: "failed" } }), "الرد هنا. ماقدرناش نوصّله على تليجرام.");
});

test("a linked lesson leads to its page and says its minute", () => {
  const series = { title: "سلسلة تجريبية", slug: "سلسلة" };
  assert.deepEqual(lessonLink({ title: "درس", series, number: 3, slug: null, at_sec: 760 }), {
    href: `/series/${encodeURIComponent("سلسلة")}/3`,
    facts: "سلسلة تجريبية · من الدقيقة 12:40",
  });
  assert.deepEqual(lessonLink({ title: "درس", series, number: 3, slug: null, at_sec: null }).facts, "سلسلة تجريبية");
  assert.deepEqual(lessonLink({ title: "محاضرة", series: null, number: null, slug: "محاضرة", at_sec: 0 }), {
    href: `/lectures/${encodeURIComponent("محاضرة")}`,
    facts: "من الدقيقة 0:00",
  });
});
