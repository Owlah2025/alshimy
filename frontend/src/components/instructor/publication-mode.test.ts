import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";

import { publicationMode } from "./revision-workflow";

const read = (relative: string) => readFileSync(join(process.cwd(), relative), "utf8");

const revision = { id: "rev-a", state: "APPROVED", title_ar: "أ", title_en: "A", sections: [] };

/**
 * D-119 (superseding D-097's first-publication review). The Instructor
 * publishes every revision, the first included. The mode still separates a
 * first publication from a later one because the words differ.
 */

test("a course that has never been live is in its first publication", () => {
  assert.equal(publicationMode({ id: "c1" }), "FIRST_PUBLICATION");
  assert.equal(
    publicationMode({ id: "c1", editable_revision: { ...revision, state: "DRAFT" } }),
    "FIRST_PUBLICATION",
  );
  assert.equal(publicationMode(null), "FIRST_PUBLICATION");
  assert.equal(publicationMode(undefined), "FIRST_PUBLICATION");
});

test("a course that has been live is published by its instructor", () => {
  assert.equal(publicationMode({ id: "c1", live_revision_id: "rev-a" }), "SUBSEQUENT_PUBLICATION");
  // The list payload carries only the identifier; the detail payload expands
  // the graph. Both must read as published.
  assert.equal(publicationMode({ id: "c1", live_revision: revision }), "SUBSEQUENT_PUBLICATION");
});

test("publication history is read from the pointer, never from the lifecycle", () => {
  // A course that was published and then delisted, archived, or suspended has
  // still been published. Reading the lifecycle here would offer "Submit for
  // review" on a course the server refuses to enqueue.
  for (const lifecycle of ["DELISTED", "ARCHIVED", "PUBLISHED"]) {
    assert.equal(
      publicationMode({ id: "c1", lifecycle, live_revision_id: "rev-a" }),
      "SUBSEQUENT_PUBLICATION",
      `lifecycle ${lifecycle} must not change the publication history`,
    );
  }
  const source = read("src/components/instructor/revision-workflow.ts");
  const rule = source.slice(source.indexOf("export function publicationMode"));
  assert.doesNotMatch(rule, /lifecycle/);
});

test("the studio publishes directly in both modes (D-119)", () => {
  const builder = read("src/components/instructor/course-builder.tsx");
  assert.match(builder, /const firstPublication = publication === "FIRST_PUBLICATION";/);
  assert.match(builder, /await publishCourseRevision\(\{/);
  assert.doesNotMatch(builder, /submitCourseRevision/);
  assert.match(builder, /firstPublication \? instructor\.submission\.firstPublished : instructor\.submission\.published/);
  const api = read("src/lib/api/authoring.ts");
  assert.match(api, /path\.revision\(input\.courseID, input\.revisionID\)\}\/publish/);
});

test("the panel swaps its words, not its checks", () => {
  const panel = read("src/components/instructor/submission-panel.tsx");
  assert.match(panel, /const publishing = mode === "SUBSEQUENT_PUBLICATION";/);
  assert.match(panel, /action: labels\.publishAction,/);
  assert.match(panel, /action: labels\.firstPublishAction,/);
  assert.doesNotMatch(panel, /labels\.submitAction/);
  // The first-publication note belongs only to a course that has never been live.
  assert.match(panel, /\{publishing \? null : \([\s\S]{0,400}first-publication-note/);
  // The note that said an administrator owns the price is gone.
  assert.doesNotMatch(panel, /submission-price-note|adminOwnsPrice/);
  // Readiness is computed once, for both modes.
  assert.equal(panel.split("submissionReadiness(").length - 1, 1);
});

test("both publication vocabularies are localized", () => {
  const en = read("src/lib/i18n/dictionaries/en.ts");
  const ar = read("src/lib/i18n/dictionaries/ar.ts");
  assert.match(en, /publishAction: "Publish changes"/);
  assert.match(ar, /publishAction: "نشر التعديلات"/);
  assert.match(en, /submitAction: "Submit for review"/);
  assert.match(ar, /submitAction: "إرسال للمراجعة"/);
  assert.match(en, /published: "Changes published\."/);
  assert.match(ar, /published: "تم نشر التعديلات\."/);
  assert.match(en, /publishServerNote: "Your changes remain private until you publish them\."/);
  assert.match(ar, /publishServerNote: "تبقى تعديلاتك خاصة حتى تنشرها\."/);
  assert.match(en, /firstPublishAction: "Publish now"/);
  assert.match(ar, /firstPublishAction: "انشر الآن"/);
  // Nothing on either publish path may imply an administrator approves first.
  for (const key of [
    "publishTitle", "publishConfirmBody", "publishServerNote",
    "firstPublishTitle", "firstPublishConfirmBody", "firstPublishServerNote",
  ]) {
    const value = en.slice(en.indexOf(`${key}:`), en.indexOf(`${key}:`) + 260);
    assert.doesNotMatch(value, /administrator|review/i, `${key} must not imply admin review`);
  }
});
