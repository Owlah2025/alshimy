import assert from "node:assert/strict";
import { test } from "node:test";
import type { QuestionRow } from "../api/admin-questions";
import { closable, inboxHref, inboxView, notesOf, wayOf } from "./inbox";

const row: QuestionRow = {
  id: "q",
  version: 1,
  code: "Q-7K3M9",
  excerpt: "سؤال تجريبي",
  category: null,
  received_at: "2026-12-25T10:00:00Z",
  status: "received",
  channel: "email",
  telegram_linked: false,
  drafting: null,
  voice: false,
  visibility: null,
  published: false,
  delivery: null,
  close_reason: null,
};

test("the address of the inbox says tab, علم and page, and what is usual is left out", () => {
  assert.equal(inboxHref({ tab: "new" }), "/admin/questions");
  assert.equal(inboxHref({ tab: "drafts", page: 1 }), "/admin/questions?tab=drafts");
  assert.equal(inboxHref({ tab: "published", category: "c1", page: 3 }), "/admin/questions?tab=published&category=c1&page=3");
});

test("an address is read back, and what it cannot mean is the first page of the new ones", () => {
  assert.deepEqual(inboxView({ tab: "closed", category: "c1", page: "2" }), { tab: "closed", category: "c1", page: 2 });
  assert.deepEqual(inboxView({}), { tab: "new", category: undefined, page: 1 });
  for (const page of ["0", "-1", "x", "1.5", "1e9", ""]) assert.equal(inboxView({ page }).page, 1, page);
  assert.equal(inboxView({ tab: "deleted" }).tab, "new");
  assert.equal(inboxView({ tab: ["closed", "new"] }).tab, "new");
  // Searched words are in no address, so nothing reads them from one (FR-039).
  assert.deepEqual(Object.keys(inboxView({ q: "سؤال" })), ["tab", "category", "page"]);
});

test("a line names the way, and whether Telegram is connected", () => {
  assert.equal(wayOf(row), "إيميل");
  assert.equal(wayOf({ ...row, channel: "telegram" }), "تليجرام · لسه مش مربوط");
  assert.equal(wayOf({ ...row, channel: "telegram", telegram_linked: true }), "تليجرام · مربوط");
});

test("a line says who is answering, but not to that admin", () => {
  const drafting = { name: "أدمن تجريبي", since: "2026-12-25T11:00:00Z", self: false };
  assert.deepEqual(notesOf({ ...row, status: "in_progress", drafting }), { answering: "أدمن تجريبي بيرد", failed: false });
  assert.deepEqual(notesOf({ ...row, status: "in_progress", drafting: { ...drafting, self: true } }), { answering: null, failed: false });
});

test("a line says that an answer did not arrive, and only then", () => {
  const answered = { ...row, status: "answered" as const };
  assert.equal(notesOf({ ...answered, delivery: { channel: "email", status: "failed", reason: "email_refused" } }).failed, true);
  for (const status of ["waiting", "sending", "sent"] as const) {
    assert.equal(notesOf({ ...answered, delivery: { channel: "email", status, reason: null } }).failed, false, status);
  }
});

test("only a question without an answer can be closed", () => {
  assert.equal(closable(row), true);
  assert.equal(closable({ ...row, status: "in_progress" }), true);
  assert.equal(closable({ ...row, status: "answered" }), false);
  assert.equal(closable({ ...row, status: "closed" }), false);
});
