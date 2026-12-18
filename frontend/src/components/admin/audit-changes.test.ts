import assert from "node:assert/strict";
import test from "node:test";
import { ar } from "../../lib/i18n/dictionaries/ar";
import { en } from "../../lib/i18n/dictionaries/en";
import { auditChanges, localizedTitle } from "./audit-changes";

const SECTION_A = "10000000-0000-0000-0000-00000000000a";
const SECTION_B = "10000000-0000-0000-0000-00000000000b";
const context = {
  course: { id: "c", title_ar: "المقرر", title_en: "The Course" },
  sections: {
    [SECTION_A]: { title_ar: "القسم أ", title_en: "Section A" },
    [SECTION_B]: { title_ar: "القسم ب", title_en: "Section B" },
  },
};

test("a price change reads as money before and after", () => {
  const changes = auditChanges(
    { old_value_minor_units: 25000, new_value_minor_units: 30000, old_offer_price_minor_units: null, offer_price_minor_units: null },
    undefined,
    "en",
    en.adminAudit.changes,
  );
  assert.deepEqual(changes, [{ label: "Price", before: "25.000 KWD", after: "30.000 KWD" }]);
});

test("a Section's price change says it is the Section's", () => {
  const metadata = { section_id: SECTION_A, old_value_minor_units: null, new_value_minor_units: 10000 };
  assert.deepEqual(auditChanges(metadata, context, "en", en.adminAudit.changes, "SECTION"), [
    { label: "Section price", before: "None", after: "10.000 KWD" },
  ]);
  assert.equal(auditChanges(metadata, context, "ar", ar.adminAudit.changes, "SECTION")[0].label, "سعر القسم");
  assert.equal(auditChanges(metadata, context, "en", en.adminAudit.changes, "COURSE")[0].label, "Price");
});

test("a first price says there was none before, in both languages", () => {
  assert.deepEqual(auditChanges({ old_value_minor_units: null, new_value_minor_units: 18000 }, undefined, "en", en.adminAudit.changes), [
    { label: "Price", before: "None", after: "18.000 KWD" },
  ]);
  assert.deepEqual(auditChanges({ old_value_minor_units: null, new_value_minor_units: 18000 }, undefined, "ar", ar.adminAudit.changes), [
    { label: "السعر", before: "لا يوجد", after: "18.000 د.ك" },
  ]);
});

test("a lesson move names both Sections, and an unresolved Section never shows its identifier", () => {
  assert.deepEqual(auditChanges({ from_section_id: SECTION_A, to_section_id: SECTION_B }, context, "en", en.adminAudit.changes), [
    { label: "Section", before: "Section A", after: "Section B" },
  ]);
  const unresolved = auditChanges({ from_section_id: SECTION_A, to_section_id: "10000000-0000-0000-0000-0000000000ff" }, context, "ar", ar.adminAudit.changes);
  assert.deepEqual(unresolved, [{ label: "القسم", before: "القسم أ", after: ar.adminAudit.changes.unknownSection }]);
  assert.doesNotMatch(JSON.stringify(unresolved), /0000000000ff/);
});

test("access dates read as dates, and malformed or unchanged values are left out", () => {
  const changes = auditChanges(
    { old_access_ends_at: "2026-01-01T00:00:00Z", new_access_ends_at: "2026-03-01T00:00:00Z", old_regular_minor_units: 5000, regular_minor_units: 5000, old_value_minor_units: "x", new_value_minor_units: 1 },
    undefined,
    "en",
    en.adminAudit.changes,
  );
  assert.equal(changes.length, 1);
  assert.equal(changes[0].label, "Access ends");
  assert.match(changes[0].before, /2026/);
  assert.deepEqual(auditChanges({}, undefined, "en", en.adminAudit.changes), []);
  assert.deepEqual(auditChanges(null, undefined, "en", en.adminAudit.changes), []);
});

test("an access end in the audit reads as the day it was set for, like the entitlement screen", () => {
  // Set for 31 Dec 2026 (Kuwait) is stored as 1 Jan 2027 00:00 Kuwait = 31 Dec 2026 21:00 UTC.
  const [change] = auditChanges(
    { old_access_ends_at: "2026-06-29T21:00:00Z", new_access_ends_at: "2026-12-31T21:00:00Z" },
    undefined,
    "en",
    en.adminAudit.changes,
  );
  assert.match(change.after, /31/);
  assert.match(change.after, /Dec/);
  assert.match(change.after, /2026/);
  assert.doesNotMatch(change.after, /2027|Jan|12:00/);
  assert.match(change.before, /29/);
  assert.doesNotMatch(change.before, /30|12:00/);
  const [defaultChange] = auditChanges(
    { old_default_access_ends_at: null, new_default_access_ends_at: "2027-06-30T21:00:00Z" },
    undefined,
    "ar",
    ar.adminAudit.changes,
  );
  assert.match(defaultChange.after, /30\D+06\D+2027/);
});

test("titles fall back to the other language rather than going blank", () => {
  assert.equal(localizedTitle({ title_ar: "", title_en: "Only English" }, "ar"), "Only English");
  assert.equal(localizedTitle(undefined, "en"), "");
});
