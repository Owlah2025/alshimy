import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

import type { OwnedCourseSummary } from "../../lib/api/catalog";
import {
  AUTHORING_SECTION_ORDER,
  authoringPlan,
  requiresInstructorAction,
  sectionAfter,
  type AuthoringSectionKey,
} from "./authoring-plan";

const position = (kind: "section" | "lesson", index: number) =>
  kind === "section" ? `Section ${index}` : `Lesson ${index}`;

function course(overrides: {
  titleAr?: string;
  titleEn?: string;
  subject?: boolean;
  priced?: boolean;
  preview?: boolean;
  previewState?: string;
  thumbnail?: boolean;
  sections?: { lessons: { video?: boolean }[] }[];
}): OwnedCourseSummary {
  return {
    id: "course-1",
    classification_model: "ACADEMIC_CATALOG",
    institution_id: "institution-1",
    subject_id: overrides.subject === false ? undefined : "subject-1",
    // D-119: a priced course; the price requirement is exercised in submission-readiness tests.
    price_minor_units: overrides.priced === false ? null : 25000,
    editable_revision: {
      id: "revision-1",
      title_ar: overrides.titleAr ?? "عنوان",
      title_en: overrides.titleEn ?? "Title",
      preview_asset_version_id: overrides.preview === false ? undefined : "preview-1",
      preview_asset_state: overrides.previewState,
      thumbnail_asset_version_id: overrides.thumbnail ? "thumbnail-1" : undefined,
      sections: (overrides.sections ?? [{ lessons: [{ video: true }] }]).map(
        (section, sectionIndex) => ({
          id: `section-${sectionIndex}`,
          title_ar: `قسم ${sectionIndex}`,
          title_en: `Section ${sectionIndex}`,
          position: sectionIndex,
          lessons: section.lessons.map((lesson, lessonIndex) => ({
            id: `lesson-${sectionIndex}-${lessonIndex}`,
            title_ar: `درس ${lessonIndex}`,
            title_en: `Lesson ${lessonIndex}`,
            position: lessonIndex,
            video_asset_version_id: lesson.video === false ? undefined : "video-1",
          })),
        }),
      ),
    },
  } as unknown as OwnedCourseSummary;
}

function stateOf(plan: ReturnType<typeof authoringPlan>, key: AuthoringSectionKey) {
  return plan.sections.find((section) => section.key === key)?.state;
}

test("a course meeting every client-checkable requirement is complete throughout", () => {
  const plan = authoringPlan(course({}), "en", position);
  for (const key of AUTHORING_SECTION_ORDER) {
    assert.equal(stateOf(plan, key), "COMPLETE", `${key} is not complete on a finished course`);
  }
  assert.equal(plan.completeCount, plan.totalCount);
  assert.equal(plan.totalCount, 5, "review is being counted as a workable section");
  assert.equal(plan.ready, true);
  assert.equal(plan.nextSection, "REVIEW");
});

/**
 * The disclosure state has to come from what the server holds, not from what the reader has looked
 * at. Each case below removes exactly one persisted fact and asserts that exactly the section
 * owning it stops being complete.
 */
test("each unmet requirement is owned by the section holding its controls", () => {
  const cases: { name: string; course: OwnedCourseSummary; section: AuthoringSectionKey }[] = [
    { name: "a missing title", course: course({ titleEn: "  " }), section: "BASICS" },
    { name: "a missing subject", course: course({ subject: false }), section: "DETAILS" },
    // D-119: the launch price has its own builder step.
    { name: "no full-course price", course: course({ priced: false }), section: "PRICING" },
    {
      name: "a lesson with no video",
      course: course({ sections: [{ lessons: [{ video: false }] }] }),
      section: "CURRICULUM",
    },
    { name: "no sections at all", course: course({ sections: [] }), section: "CURRICULUM" },
    {
      name: "a section with no lessons",
      course: course({ sections: [{ lessons: [] }] }),
      section: "CURRICULUM",
    },
  ];

  for (const scenario of cases) {
    const plan = authoringPlan(scenario.course, "en", position);
    assert.notEqual(
      stateOf(plan, scenario.section),
      "COMPLETE",
      `${scenario.name} left ${scenario.section} looking finished`,
    );
    for (const key of AUTHORING_SECTION_ORDER) {
      if (key === scenario.section || key === "REVIEW") continue;
      assert.equal(
        stateOf(plan, key),
        "COMPLETE",
        `${scenario.name} was blamed on ${key} as well`,
      );
    }
  }
});

// A collapsed section that is quietly holding unmet requirements is the failure this pattern
// invites. The count has to be on the header, so it has to be on the plan.
test("a section carries its own outstanding requirements so a closed header can count them", () => {
  const plan = authoringPlan(
    course({ sections: [{ lessons: [] }, { lessons: [{ video: false }] }] }),
    "en",
    position,
  );
  const curriculum = plan.sections.find((section) => section.key === "CURRICULUM");
  assert.ok(curriculum);
  assert.equal(curriculum!.outstanding.length, 2, "the empty section and the missing video");
  assert.deepEqual(
    curriculum!.outstanding.map((requirement) => requirement.key).sort(),
    ["LESSON_VIDEOS", "SECTION_LESSONS"],
  );
  // The offenders come through by title, which is how the reader finds them.
  assert.ok(
    curriculum!.outstanding.some((requirement) => requirement.offenders.length > 0),
    "no outstanding requirement names what failed it",
  );
});

/**
 * D-101a — optional media is not a workflow blocker.
 *
 * The authority is the server's own submission validation,
 * `backend/internal/catalog/validation.go`: the public preview is validated only when
 * `PreviewAssetVersionID` is present and non-empty (§82), and the cover only when
 * `ThumbnailAssetVersionID` is present (§92). Neither absence produces a violation, so a course
 * carrying neither is submittable.
 *
 * Before this, `previewAttached === false` was reported as `INCOMPLETE`. A course the server would
 * have accepted therefore read as "3/4 complete" and the studio opened the media section as the
 * next thing to do — a requirement the product does not have, invented by the client.
 *
 * These assert the five states the section can be in and, separately, that only the real ones move
 * the workflow.
 */
test("optional media that is absent is not an outstanding requirement", () => {
  const plan = authoringPlan(
    course({ preview: false, thumbnail: false }),
    "en",
    position,
  );

  assert.equal(stateOf(plan, "PREVIEW"), "OPTIONAL", "an absent optional cover reads as unfinished");
  assert.equal(
    plan.sections.find((section) => section.key === "PREVIEW")!.outstanding.length,
    0,
    "an absent optional preview was counted as an outstanding requirement",
  );
  assert.equal(requiresInstructorAction("OPTIONAL"), false);
});

test("a course the server would accept reports itself finished and points at review", () => {
  // Everything the server actually checks is met, and neither optional asset is attached.
  const plan = authoringPlan(
    course({ preview: false, thumbnail: false }),
    "en",
    position,
  );

  assert.equal(plan.ready, true, "the fixture is not actually server-ready");
  assert.equal(
    plan.completeCount,
    plan.totalCount,
    `a submittable course reported ${plan.completeCount}/${plan.totalCount}`,
  );
  assert.equal(
    plan.nextSection,
    "REVIEW",
    "the studio opened optional media as the next thing to do on a submittable course",
  );
  assert.equal(
    sectionAfter(plan, "BASICS"),
    "REVIEW",
    "progression walked into optional media rather than to review",
  );
});

test("an attached preview is reported by its real server state", () => {
  const ready = authoringPlan(course({ previewState: "READY" }), "en", position);
  assert.equal(stateOf(ready, "PREVIEW"), "COMPLETE");
  assert.equal(ready.nextSection, "REVIEW", "a ready preview blocked the workflow");

  // Older authoring responses did not project a media state at all; a selected asset with no state
  // is the ready case, exactly as `recoverMediaPhase` reads it.
  const unstated = authoringPlan(course({}), "en", position);
  assert.equal(stateOf(unstated, "PREVIEW"), "COMPLETE");

  // Attached and still being worked on: real, visible, and not something the instructor can act on.
  const processing = authoringPlan(course({ previewState: "PROCESSING" }), "en", position);
  assert.equal(stateOf(processing, "PREVIEW"), "PROCESSING");
  assert.equal(requiresInstructorAction("PROCESSING"), false);
  assert.equal(processing.nextSection, "REVIEW", "waiting on the server was treated as a task");

  // A cover on its own, with no preview, is equally acceptable to the server.
  const coverOnly = authoringPlan(
    course({ preview: false, thumbnail: true }),
    "en",
    position,
  );
  assert.equal(stateOf(coverOnly, "PREVIEW"), "COMPLETE");
});

test("media that failed or cannot be resolved is still surfaced as attention", () => {
  // The server's own terminal failure states, not an invented "FAILED" literal: these are the
  // values `isTerminalState` recognises, so this cannot pass by agreeing with itself.
  for (const state of ["PROCESS_FAILED", "SCAN_FAILED", "SCAN_ERROR"]) {
    const failed = authoringPlan(course({ previewState: state }), "en", position);
    assert.equal(stateOf(failed, "PREVIEW"), "ATTENTION", `${state} was not surfaced`);
    assert.equal(failed.nextSection, "PREVIEW", `${state} was not reachable as work`);
  }

  // `UPLOADED` means the bytes were never completed, which `recoverMediaPhase` reads as failed.
  const abandoned = authoringPlan(course({ previewState: "UPLOADED" }), "en", position);
  assert.equal(stateOf(abandoned, "PREVIEW"), "ATTENTION");

  // The cover upload's own unresolved state blocks submission in the studio, so it is a real
  // action even though nothing about it appears in the server's readiness rules.
  const blockedCover = authoringPlan(
    course({ preview: false, thumbnail: false }),
    "en",
    position,
    { thumbnailUnresolved: true },
  );
  assert.equal(stateOf(blockedCover, "PREVIEW"), "ATTENTION");
  assert.equal(requiresInstructorAction("ATTENTION"), true);
  assert.equal(blockedCover.nextSection, "PREVIEW");
  assert.notEqual(
    blockedCover.completeCount,
    blockedCover.totalCount,
    "a blocking cover was counted as needing nothing",
  );
});

test("the workflow opens on the first section the instructor must act on", () => {
  assert.equal(authoringPlan(course({ titleAr: "" }), "en", position).nextSection, "BASICS");
  assert.equal(authoringPlan(course({ subject: false }), "en", position).nextSection, "DETAILS");
  assert.equal(
    authoringPlan(course({ sections: [] }), "en", position).nextSection,
    "CURRICULUM",
  );
  assert.equal(
    authoringPlan(course({ preview: false, thumbnail: false }), "en", position, {
      thumbnailUnresolved: true,
    }).nextSection,
    "PREVIEW",
    "a cover that will not resolve is a real action and must still be reachable",
  );
});

/**
 * Progression moves forward from where the reader is, and never sends them back through a section
 * they have already passed. An instructor correcting one title on a finished course would otherwise
 * be walked from the top of the workflow again on every save.
 */
test("advancing goes to the next outstanding section after the one being left", () => {
  const finished = authoringPlan(course({}), "en", position);
  assert.equal(sectionAfter(finished, "BASICS"), "REVIEW", "a finished course ends at review");

  const noCurriculum = authoringPlan(course({ sections: [] }), "en", position);
  assert.equal(sectionAfter(noCurriculum, "BASICS"), "CURRICULUM");
  assert.equal(sectionAfter(noCurriculum, "CURRICULUM"), "REVIEW");

  const noSubject = authoringPlan(course({ subject: false }), "en", position);
  assert.equal(sectionAfter(noSubject, "BASICS"), "DETAILS");
  // Already past it: the outstanding DETAILS section is not reopened by leaving PREVIEW.
  assert.equal(sectionAfter(noSubject, "PREVIEW"), "REVIEW");
});

/* --------------------------------------------------- properties of the shell */

function readInstructorSource(file: string): string {
  const frontend = process.cwd().endsWith("/frontend")
    ? process.cwd()
    : path.join(process.cwd(), "frontend");
  return fs.readFileSync(
    path.join(frontend, "src", "components", "instructor", file),
    "utf8",
  );
}

/**
 * D-119 item 13: one active step, every step directly reachable, and the active step moves only
 * on an explicit act. Asserted where it is decided rather than through a browser.
 */
test("the builder shows one active step and never locks one", () => {
  const shell = readInstructorSource("authoring-workflow.tsx");
  assert.match(shell, /aria-current=\{current \? "step" : undefined\}/, "the active step is not announced");
  assert.ok(!/Accordion/.test(shell), "the builder still renders steps as disclosures");
  assert.ok(
    !/disabled=\{[^}]*state[^}]*\}/.test(shell),
    "the builder disables a step by its completion state",
  );
  // The step changes through `go`, reached only from the step list, Previous/Next and `advance` —
  // never from a change, blur or focus handler.
  assert.ok(
    !/onBlur|onFocus|onChange/.test(shell),
    "the builder reacts to focus or field changes",
  );
  const advanceCallers = [...shell.matchAll(/advance\(section\)/g)];
  assert.equal(advanceCallers.length, 2, "progression is raised from somewhere unexpected");
  assert.match(shell, /stepFromSearch\(window\.location\.search/, "a deep link does not open its step");
});

test("the studio advances only after the server has accepted the save", () => {
  const builder = readInstructorSource("course-builder.tsx");
  const handler = builder.slice(
    builder.indexOf("const handleSaveRevision"),
    builder.indexOf("const handleAddSection"),
  );
  const accepted = handler.indexOf("await updateCourseRevision");
  const advanced = handler.indexOf("setBasicsAdvanceToken");
  assert.ok(accepted >= 0 && advanced > accepted, "the studio advances before the server replies");
  assert.ok(
    handler.includes('setDetailsOutcome("FAILED")'),
    "a refused save is not reported as one",
  );
  // "Saved" is never asserted from anywhere but the resolved call.
  const savedAssignments = [...builder.matchAll(/setDetailsOutcome\("SAVED"\)/g)];
  assert.equal(savedAssignments.length, 1, "the studio claims a save from more than one place");
});

test("the studio warns before losing genuinely unsaved course details", () => {
  const builder = readInstructorSource("course-builder.tsx");
  assert.match(builder, /const detailsDirty =/, "unsaved work is not derived from the server copy");
  assert.match(builder, /addEventListener\("beforeunload", warn\)/);
  assert.ok(
    !/localStorage|sessionStorage/.test(builder),
    "authored course content is being cached in the browser",
  );
});

test("D-102 reordering affordances are backed by scoped server commands", () => {
	const curriculum = readInstructorSource("curriculum-builder.tsx");
	const api = fs.readFileSync(path.join(process.cwd(), "src/lib/api/authoring.ts"), "utf8");
	assert.match(curriculum, /section-drag-handle-/);
	assert.match(curriculum, /lesson-drag-handle-/);
	assert.match(api, /export async function reorderSections/);
	assert.match(api, /export async function reorderLessons/);
	assert.match(api, /section_ids: input\.sectionIDs/);
	assert.match(api, /lesson_ids: input\.lessonIDs/);
});

test("switching lessons never unmounts an upload that is still moving bytes", () => {
  // One active lesson (D-119 item 13) must not abort a transfer: an upload control unmounting
  // stops it. A busy control holds its lesson, whose editor then stays mounted but hidden.
  const curriculum = readInstructorSource("curriculum-builder.tsx");
  assert.match(curriculum, /\{active \|\| held \? \(\s*<div id=\{`lesson-editor-\$\{lesson\.id\}`\} hidden=\{!active\}/);
  // The inspector column mounts the active lesson and every held one, from any section — not only
  // the open one — and switching inspector tabs hides panels rather than unmounting them.
  assert.match(curriculum, /\.filter\(\(lesson\) => lesson\.id === focus\.lessonID \|\| holds\.held\.has\(lesson\.id\)\)/);
  assert.match(curriculum, /const inspected = sections\.flatMap\(/);
  assert.match(curriculum, /held=\{holds\.held\.has\(lesson\.id\)\}/);
  for (const tab of ["video", "notes", "access", "more"]) {
    assert.match(curriculum, new RegExp(`role="tabpanel" id=\\{panelID\\("${tab}"\\)\\} aria-labelledby=\\{tabID\\("${tab}"\\)\\} hidden=\\{tab !== "${tab}"\\}`));
  }
  assert.match(curriculum, /<LessonUploadHoldProvider value=\{holds\}>/);
  for (const control of ["lesson-video-upload.tsx", "lesson-resource-upload.tsx"]) {
    assert.match(readInstructorSource(control), /useHoldLessonWhile\(lessonID, busy \|\| resumable\.running\)/, control);
  }
});

test("an upload running in a builder step keeps that step mounted, hidden, when another step is shown", () => {
  const workflow = readInstructorSource("authoring-workflow.tsx");
  // One keyed slot per step: shown or held, the step keeps its place and is never remounted.
  assert.match(workflow, /step\.key === shown \|\| stepHolds\.held\.has\(step\.key\)/);
  assert.match(workflow, /key=\{step\.key\}\s*hidden=\{step\.key !== shown\}/);
  assert.match(workflow, /<StepHoldProvider step=\{step\.key\} set=\{stepHolds\.set\}>/);
  const hold = readInstructorSource("lesson-upload-hold.tsx");
  assert.match(hold, /export function useHoldLessonWhile[\s\S]*useHoldStepWhile\(holding\);\s*\}/);
  assert.match(readInstructorSource("public-preview-upload.tsx"), /useHoldStepWhile\(busy \|\| resumable\.running\)/);
  // A cover image still uploading holds its step the same way.
  assert.match(readInstructorSource("course-thumbnail-upload.tsx"), /useHoldStepWhile\(busy\)/);
  // Smart Matching counts only the uploads that really started and names the ones it left out.
  const matching = readInstructorSource("smart-matching-panel.tsx");
  assert.match(matching, /const skipped = manager\.enqueue\(requests\);/);
  assert.match(matching, /count: requests\.length - skipped\.length/);
  assert.match(matching, /labels\.alreadyUploading/);
});

test("the studio never says there are no courses before the course list has loaded", () => {
  const builder = readInstructorSource("course-builder.tsx");
  // The builder's "not found" is behind the loading branch, so it cannot appear while the Course loads.
  assert.match(builder, /\) : loading \? \([\s\S]{0,400}course-workspace-loading[\s\S]{0,200}\) : \(\s*<EmptyState/);
  // My courses returns its placeholders before it ever considers the list empty.
  const grid = readInstructorSource("instructor-course-grid.tsx");
  assert.match(grid, /if \(loading\) \{[\s\S]{0,300}SkeletonBlock[\s\S]{0,200}\}\s*if \(courses\.length === 0\) \{/);
});

test("the earlier-classification panel offers only legacy drafts, and is absent when there are none", () => {
  const panel = readInstructorSource("taxonomy-assignment-panel.tsx");
  assert.match(panel, /courses\.filter\(\(course\) => !isAcademicCourse\(course\) && course\.editable_revision\?\.id\)/);
  assert.match(panel, /if \(editable\.length === 0\) return null;/);
});
