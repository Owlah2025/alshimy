import assert from "node:assert/strict";
import { test } from "node:test";
import type { Delivery, Question } from "../api/admin-questions";
import { ProblemError } from "../api/problem";
import { strings } from "../strings";
import { answered, deliveryLine, fieldsOf, inputOf, isOnItsWay, nextWay, sendOnce, sentence, theirsIsOver } from "./desk";
import { emptyAnswer } from "./draft";

const words = strings.desk;
const now = new Date("2026-12-25T15:00:00Z");

const question = (from: Partial<Question> = {}): Question => ({
  id: "q",
  version: 3,
  code: "SH-0001",
  question: "سؤال تجريبي",
  category: null,
  received_at: "2026-12-25T10:00:00Z",
  status: "in_progress",
  channel: "email",
  telegram_linked: false,
  drafting: null,
  published: false,
  close_reason: null,
  name: null,
  personal_deleted: false,
  answer: null,
  publication: null,
  deliveries: [],
  ...from,
});
const sent = (from: Partial<Delivery> = {}): Delivery => ({
  channel: "email",
  status: "sent",
  reason: null,
  created_at: "2026-12-25T12:00:00Z",
  sent_at: "2026-12-25T12:01:00Z",
  next_attempt_at: null,
  ...from,
});
const problem = (status: number, code: string) => new ProblemError({ type: "", title: "", status, code } as ConstructorParameters<typeof ProblemError>[0]);

const answer: NonNullable<Question["answer"]> = {
  text: "[نص رد الشيخ]",
  voice: { id: "v", duration_sec: 134 },
  lesson: { item_id: "l", title: "درس تجريبي", series: { title: "سلسلة تجريبية", slug: "s" }, number: 2, slug: null, at_sec: 760, public: true },
  visibility: "publishable",
  sent_at: null,
  sent_by: null,
  edited_at: null,
};

test("what is stored goes into the fields and comes out the same", () => {
  assert.deepEqual(inputOf(fieldsOf(answer)), { text: "[نص رد الشيخ]", voice_id: "v", item_id: "l", item_at_sec: 760, visibility: "publishable" });
  assert.equal(fieldsOf(answer).minute, "12:40");
  assert.deepEqual(inputOf(fieldsOf(null)), emptyAnswer);
});

test("a minute that is no time, or without its lesson, is not sent", () => {
  const fields = fieldsOf(answer);
  assert.equal(inputOf({ ...fields, minute: "12:" }).item_at_sec, null);
  assert.equal(inputOf({ ...fields, lesson: null }).item_at_sec, null);
  assert.equal(inputOf({ ...fields, lesson: { ...fields.lesson!, duration: 600 } }).item_at_sec, null);
});

test("Telegram is the way only for somebody who pressed Start, and while it is on", () => {
  const telegram = question({ channel: "telegram", telegram_linked: true });
  assert.equal(nextWay(telegram, true), "telegram");
  assert.equal(nextWay(telegram, false), "email");
  assert.equal(nextWay({ ...telegram, telegram_linked: false }, true), "email");
  assert.equal(nextWay(question({ telegram_linked: true }), true), "email");
});

test("each sending says where it stands", () => {
  const line = (from: Partial<Delivery>) => deliveryLine(sent(from), now);
  assert.deepEqual(line({}), { text: "اتبعت بالإيميل · 25 ديسمبر", failed: false });
  assert.deepEqual(line({ channel: "telegram" }), { text: "اتبعت على تليجرام · 25 ديسمبر", failed: false });
  assert.deepEqual(line({ channel: "telegram", reason: "voice_refused" }), {
    text: "اتبعت على تليجرام · 25 ديسمبر. التسجيل راح كرابط.",
    failed: false,
  });
  assert.deepEqual(line({ status: "waiting", sent_at: null, next_attempt_at: "2026-12-25T15:00:00Z" }), { text: words.onItsWay, failed: false });
  assert.deepEqual(line({ status: "sending", sent_at: null }), { text: words.onItsWay, failed: false });
  const later = { status: "waiting", sent_at: null, next_attempt_at: "2026-12-25T15:30:00Z" } as const;
  for (const reason of ["network", "timeout", "service"]) {
    assert.deepEqual(line({ ...later, reason }), { text: "الخدمة مش بترد. هنجرّب تاني الساعة 5:30 م.", failed: false }, reason);
  }
  assert.equal(line({ ...later, reason: "slow_down" })?.text, `${words.reasons.slow_down} هنجرّب تاني الساعة 5:30 م.`);
  // It waits for the next day, not for a time that is a guess.
  assert.equal(line({ ...later, reason: "daily_limit" })?.text, "وصلنا لحد الإيميلات النهارده. هيتبعت بكرة لوحده.");
  assert.equal(line({ ...later, reason: "email_key" })?.text, "فيه مشكلة في إعدادات الإرسال. كلّم اللي بيبني. هنجرّب تاني الساعة 5:30 م.");
});

test("a sending that failed says why, and one that was replaced says nothing", () => {
  const failed = (reason: string | null) => deliveryLine(sent({ status: "failed", sent_at: null, reason }), now);
  assert.deepEqual(failed("email_refused"), { text: "الرد ما وصلش. الإيميل ده مش بيستقبل.", failed: true });
  assert.deepEqual(failed("network"), { text: "الرد ما وصلش. الخدمة مش بترد.", failed: true });
  assert.deepEqual(failed("bot_refused"), { text: "الرد ما وصلش. فيه مشكلة في إعدادات الإرسال. كلّم اللي بيبني.", failed: true });
  // These two say themselves what became of the answer.
  assert.deepEqual(failed("chat_gone"), { text: "السائل قفل البوت. اتبعت بالإيميل.", failed: true });
  assert.deepEqual(failed("unclear"), { text: "مش متأكدين إن الرد وصل كله.", failed: true });
  // A reason that this page does not know yet.
  assert.deepEqual(failed("something_new"), { text: "الرد ما وصلش.", failed: true });
  assert.equal(deliveryLine(sent({ status: "cancelled" }), now), null);
});

test("after sending: how far it is, and who can read it", () => {
  const out = answered(question(), { ...answer, visibility: "private" });
  assert.equal(sentence({ ...out, deliveries: [sent({ channel: "telegram" })] }), "اتبعت الرد على تليجرام. الرد خاص ومش هيتنشر.");
  assert.equal(sentence({ ...out, deliveries: [sent()] }), "اتبعت الرد بالإيميل. الرد خاص ومش هيتنشر.");
  assert.equal(
    sentence({ ...answered(question(), answer), deliveries: [sent({ status: "waiting" })] }),
    "بيتبعت… السؤال دخل قائمة النشر، وأي أدمن يقدر يراجع صياغته وينشره.",
  );
  assert.equal(isOnItsWay({ ...out, deliveries: [sent({ status: "sending" }), sent()] }), true);
  assert.equal(isOnItsWay({ ...out, deliveries: [sent(), sent({ status: "failed" })] }), false);
  assert.equal(isOnItsWay(out), false);
});

test("the other admin only wrote, or it is over", () => {
  assert.equal(theirsIsOver(question()), false);
  assert.equal(theirsIsOver(question({ status: "answered" })), true);
  assert.equal(theirsIsOver(question({ status: "closed" })), true);
});

test("an answer that was sent although no word of it came back is not sent twice, and is nobody else's", async () => {
  const input = inputOf(fieldsOf(answer));
  const there = answered(question(), answer);
  const lost = () => Promise.reject(new TypeError("no network"));
  const over = () => Promise.reject(problem(409, "UNSUPPORTED_STATE_TRANSITION"));

  assert.equal(await sendOnce(input, lost, async () => there), there);
  assert.equal(await sendOnce(input, over, async () => there), there);
  // Not there yet, or nobody answers: the failure stands.
  await assert.rejects(sendOnce(input, lost, async () => question({ answer })), TypeError);
  await assert.rejects(sendOnce(input, lost, lost), TypeError);
  // Another admin's answer is a conflict.
  const theirs = answered(question(), { ...answer, text: "رد تاني" });
  await assert.rejects(sendOnce(input, over, async () => theirs), ProblemError);
  // What the server refuses is not looked for.
  let looked = 0;
  await assert.rejects(sendOnce(input, () => Promise.reject(problem(422, "ANSWER_EMPTY")), async () => ((looked += 1), there)), ProblemError);
  assert.equal(looked, 0);
});
