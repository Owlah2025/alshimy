# Attempts: the clock, storing, grading, the message

What server, page and worker owe each other while an exam runs and afterwards. Decisions: [research.md](../research.md)
R9–R14. The routes are in [http-api.md](http-api.md).

## Numbers

| What | Value | |
|---|---|---|
| time after the end in which answers are taken | 30 seconds | `BR-E6` |
| the page stores | 2 seconds after a change, at each change of question | |
| a request without a change | every 20 seconds | |
| waiting for one request | 10 seconds, then again after 1, 2, 4, 8, 8 … seconds | |
| the worker looks for ended attempts | every 5 seconds | |
| students' names, emails, texts in a log | none | |

They are constants in one file, `exams/rules.go`; the page gets those it needs from the server.

## Starting

Asked in this order; the first one that fits is the answer:

| Case | Answer |
|---|---|
| a running attempt of this student whose time is not over | this attempt, 200 |
| the exam is not open for new starts, or there is none, or nobody may know of its series | `EXAM_CLOSED` |
| an attempt waits for grading | `AWAITING_GRADING` |
| a graded attempt is passed | `ALREADY_PASSED` |
| as many attempts as the exam allows | `NO_ATTEMPTS_LEFT` |
| the name does not fit `BR-A2` | `NAME_INCOMPLETE` |
| the session ends before end + 30 seconds | `SIGN_IN_AGAIN` |
| none of these | a new attempt, 201 |

**Time is over** 30 seconds after the end, here and everywhere below. Until then a running attempt is still this attempt: its
last answers may be on their way. After it the attempt is submitted first, then the table is asked.

## While it runs

The page keeps for each question what was typed last, and whether the server confirmed it.

```text
request   {holder, seq, answers: [{question, choice|essay}]}       only what is not confirmed; may be empty
answer    {seq, remaining_ms}
```

| The server finds | It does |
|---|---|
| another holder | 409 `HELD_ELSEWHERE`, nothing is written |
| submitted already | 409 `SUBMITTED` |
| more than 30 seconds after the end | submits what is stored, 409 `SUBMITTED` |
| `seq` not above the stored one | writes nothing, answers with the stored number |
| a question that is not in the version, an option that is not in the question, a text that is too long | 422, nothing is written |
| else | writes the answers, `saved_seq`, `saved_at` in one transaction |

- An empty text or `null` deletes the answer of the question.
- The page changes "stored" to "not stored" at the first key press and back only after the server confirmed this text.
- The page stops taking answers when its own clock reaches 0, and submits.

**The page's clock.** `remaining_ms` arrives, `performance.now()` is read, and the difference counts down. It is asked again
with every request, when the page comes back to the front, and when `Date.now()` and `performance.now()` moved apart by more
than two seconds. The time that is shown never grows by more than a request took.

**Taking over.** Opening the page of a running attempt always asks for a new holder and gets the paper with it. The page
before learns it with its next request, 20 seconds later at most. «كمّل هنا» asks again.

**What was typed and not confirmed** is kept in `sessionStorage` with the holder it was typed under. A page that is loaded
again sends this holder as `after`, and as `as` a random one that it wants to have now. When nobody held the attempt in
between, the attempt gets that holder, the answer says `continues: true`, and the page lays its texts over the stored ones and
sends them. Otherwise the server makes a holder, and the page drops its texts: the other page is newer. A copied tab has the
same memory, but only the first of the two continues. When the answer gets lost, the page asks with the same two again: the
attempt then has the holder `as`, which only this page can know, so it still continues. Without anything to continue both are
null.

## Submitting

`{holder, seq, answers}` stores the last answers under the same rules, then submits. Repeated: 200 with the state. Another
holder, while it runs: 409, as above. A number that is not above the stored one submits nothing: the student went on after it.
The answer is then an attempt that runs, and the page sends a newer number. After the 30 seconds: 200, with what the server has submitted, and the page says «الوقت خلص. اتسلّمت
الإجابات اللي كانت محفوظة.»

What submitting does, once, whoever calls it:

1. `submitted_at` = now, or the end when the server does it; `submitted_by`.
2. `auto_points` = right answers of the first two kinds.
3. No essay in the version: verdict, `essay_points` 0, `graded`.
4. Essays: a row for each one without an answer, with 0 points; `pending_grading`.

## What the student gets

| | running | waiting | graded, answers not open yet | graded, answers open |
|---|---|---|---|---|
| questions and options | yes | no | no | yes |
| kind, points, longest answer | yes | no | no | yes |
| own answers | yes | no | no | yes |
| points of the first two kinds | no | yes | yes | yes |
| total, percent, verdict | no | no | yes | yes |
| points and comment of each essay | no | no | yes, without the question's text | yes |
| right answer, explanation | no | no | no | yes |
| who graded | no | no | no | no |
| notes for the grader | no | no | no | no |

**Answers are open** when the attempt is graded, **no attempt of this student and exam runs**, and one of these holds: the
exam says `each`; an attempt of this exam is passed; no attempt is left. The second condition matters for the last attempt:
while it runs none is left, and the questions are the same.

Essays of a graded attempt whose answers are not open are named «السؤال المقالي 1», «2», with points and comment.

## Grading

| Action | Rules |
|---|---|
| all four | never for an attempt of one's own: `OWN_ATTEMPT` |
| storing points | waiting attempts only; whole numbers from 0 to the points of the question; comment up to 1,000 characters; `If-Match` |
| releasing | every essay has points; `If-Match`; the total of the page equals the server's, else 409 `TOTAL_CHANGED`. Sets `essay_points`, `passed`, `graded_by`, `graded_at`, `release` + 1, empties `reopened_at`; audit; a notice when a chat is there |
| taking back | graded, with essays; no other attempt of this student and exam that runs or waits (`ANOTHER_ATTEMPT_OPEN`); from 008 on no award. Keeps points and comments, empties verdict and `essay_points`, sets `reopened_at`; a notice that still waits is `cancelled` |
| deleting | not while it runs; from 008 on no award; its answers and notices go with it |

The audit log gets: action, id of the attempt, id of the exam, points before and after. No name and no text.

## The message

In the worker, every 5 seconds, one at a time, after the deliveries of 006. Claim, five minutes, as there.

1. The chat is read at this moment. None, or the account is stopped: `cancelled`.
2. `begun_at` = now, then `sendMessage`: no preview, no `parse_mode`, one button «افتح حسابي» to `/me`.
3. The table in research R14.

```text
نتيجة اختبار «{series}»
{points} من {total} ({percent}%) · {ناجح | لم تنجح هذه المرة}
```

Without a bot, or while the admins have it switched off, a release writes no notice, and one that still waits is
`cancelled` (`bot_refused`): it would come as old news. One that belongs to another release than the attempt has now is
`cancelled` (`reopened`).

After a stop between 2 and 3 the row has `begun_at` and no end: `unclear`, and it is not sent again. The panel shows with
each attempt whether its message went out.

`/start me_{token}`:

| The bot gets | It answers |
|---|---|
| a known token within ten minutes, in a private chat | «تم الربط ✅ نتايج اختباراتك هتوصلك هنا» |
| anything else that begins with `me_` | «الرابط ده مش شغال. افتح حسابي ودوس «اربط تليجرام» تاني.» |

Without a bot, or while it is switched off, «حسابي» has no line about Telegram.

## The fake Telegram

006's `telegram-fixture` is enough. Exams need a clock that can be moved: `cmd/e2e-seed` gets an order, like the one that
issues a session today, that moves start and end of one attempt into the past. Like the rest of that tool it is a test
program, not in any image, and refuses every database that is not one of a test run.
