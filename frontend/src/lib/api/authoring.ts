import { authenticatedRequest } from "./http";
import type {
  CourseRevisionWire,
  LessonFileWire,
  LessonReleaseState,
  LessonWire,
  OwnedCourseSummary,
	RevisionAudienceWire,
  SectionWire,
} from "./catalog";

/**
 * Instructor Course authoring commands.
 *
 * Every function here is a thin, typed call onto a route the Go API already
 * serves. Nothing in this module holds Course state: the server's response is
 * the only persisted Course state. Callers either install that canonical
 * response or re-read the owned-Course graph.
 */

export type AuthoringInput = {
  locale: "ar" | "en";
  csrf: string;
};

export type CourseWire = OwnedCourseSummary & {
  editable_revision?: CourseRevisionWire;
};

function requireCSRF(input: AuthoringInput): void {
  if (!input.csrf) {
    throw new Error(
      input.locale === "ar" ? "رمز CSRF للجلسة مفقود" : "Session CSRF token is missing",
    );
  }
}

function requireResult<T>(result: T | null, locale: "ar" | "en"): T {
  if (result === null) {
    throw new Error(locale === "ar" ? "لم يرجع الخادم نتيجة" : "The server returned an empty result");
  }
  return result;
}

const path = {
  course: (courseID: string) => `/courses/${encodeURIComponent(courseID)}`,
  revision: (courseID: string, revisionID: string) =>
    `/courses/${encodeURIComponent(courseID)}/revisions/${encodeURIComponent(revisionID)}`,
};

/**
 * Begins a new editable revision of an already-published Course.
 *
 * The server clones the live revision — metadata, taxonomy, sections, Lessons, and their Asset
 * Version references — into a fresh `DRAFT` and leaves `live_revision_id` pointing at the published
 * revision, so Students keep seeing the published Course throughout.
 *
 * Safe to call more than once: the server keeps at most one active candidate per Course and returns
 * the existing `DRAFT`/`CHANGES_REQUESTED`/`PENDING_REVIEW` revision instead of cloning a second.
 */
export async function createCandidateRevision(
  input: AuthoringInput & { courseID: string },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const candidate = await authenticatedRequest<CourseRevisionWire>(
    `${path.course(input.courseID)}/candidate`,
    "PUT",
    input.locale,
    input.csrf,
  );
  return requireResult(candidate, input.locale);
}

/**
 * Creates a Course on the Academic Catalog model (D-093 §1, T4-B).
 *
 * The university is required. The canonical Subject is normally supplied; T4-D
 * may omit it only for a subject-less draft immediately attached to a request.
 * There is deliberately
 * no classification argument: the server derives ACADEMIC_CATALOG from the
 * academic context, so this module offers no way to create a legacy Course.
 * Existing legacy Courses stay editable through their own compatibility surface
 * until T5 migrates them.
 */
export async function createCourse(
  input: AuthoringInput & {
    titleAr: string;
    titleEn: string;
    descriptionAr: string;
    descriptionEn: string;
    institutionID: string;
    subjectID?: string;
  },
): Promise<CourseWire> {
  requireCSRF(input);
  const created = await authenticatedRequest<CourseWire>("/courses", "POST", input.locale, input.csrf, {
    title_ar: input.titleAr,
    title_en: input.titleEn,
    description_ar: input.descriptionAr,
    description_en: input.descriptionEn,
    institution_id: input.institutionID,
    ...(input.subjectID ? { subject_id: input.subjectID } : {}),
  });
  return requireResult(created, input.locale);
}

/**
 * Corrects the canonical Subject of an Academic Course that has never been
 * published.
 *
 * Every lifecycle rule lives on the server: never published, no candidate under
 * review, active Subject, same Institution. This call does not pre-judge them —
 * a refusal comes back as a semantic problem the surface reports.
 */
export async function setCourseSubject(
  input: AuthoringInput & { courseID: string; subjectID: string },
): Promise<CourseWire> {
  requireCSRF(input);
  const updated = await authenticatedRequest<CourseWire>(
    `/courses/${encodeURIComponent(input.courseID)}/subject`,
    "PUT",
    input.locale,
    input.csrf,
    { subject_id: input.subjectID },
  );
  return requireResult(updated, input.locale);
}

/**
 * Updates the named editable revision.
 *
 * The Go handler binds a complete revision body, so every localized field is
 * sent on every call. Sending a partial body would blank the fields it omits.
 */
export async function updateCourseRevision(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    titleAr: string;
    titleEn: string;
    descriptionAr: string;
    descriptionEn: string;
    majorTermID?: string;
    subjectTermID?: string;
    studyYear?: string;
  },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const updated = await authenticatedRequest<CourseRevisionWire>(
    path.revision(input.courseID, input.revisionID),
    "PATCH",
    input.locale,
    input.csrf,
    {
      title_ar: input.titleAr,
      title_en: input.titleEn,
      description_ar: input.descriptionAr,
      description_en: input.descriptionEn,
      major_term_id: input.majorTermID || undefined,
      subject_term_id: input.subjectTermID || undefined,
      study_year: input.studyYear || undefined,
    },
  );
  return requireResult(updated, input.locale);
}

export async function setRevisionAudience(
	input: AuthoringInput & { courseID: string; revisionID: string; programIDs: string[] },
): Promise<RevisionAudienceWire> {
	requireCSRF(input);
	const audience = await authenticatedRequest<RevisionAudienceWire>(
		`/courses/${encodeURIComponent(input.courseID)}/revisions/${encodeURIComponent(input.revisionID)}/audience`,
		"PUT",
		input.locale,
		input.csrf,
		{ program_ids: input.programIDs },
	);
	return requireResult(audience, input.locale);
}

export async function resetRevisionAudience(
	input: AuthoringInput & { courseID: string; revisionID: string },
): Promise<RevisionAudienceWire> {
	requireCSRF(input);
	const audience = await authenticatedRequest<RevisionAudienceWire>(
		`/courses/${encodeURIComponent(input.courseID)}/revisions/${encodeURIComponent(input.revisionID)}/audience`,
		"DELETE",
		input.locale,
		input.csrf,
	);
	return requireResult(audience, input.locale);
}

export async function addSection(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    titleAr: string;
    titleEn: string;
  },
): Promise<SectionWire> {
  requireCSRF(input);
  const created = await authenticatedRequest<SectionWire>(
    `${path.revision(input.courseID, input.revisionID)}/sections`,
    "POST",
    input.locale,
    input.csrf,
    { title_ar: input.titleAr, title_en: input.titleEn },
  );
  return requireResult(created, input.locale);
}

export async function updateSection(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    sectionID: string;
    titleAr: string;
    titleEn: string;
  },
): Promise<SectionWire> {
  requireCSRF(input);
  const updated = await authenticatedRequest<SectionWire>(
    `${path.revision(input.courseID, input.revisionID)}/sections/${encodeURIComponent(input.sectionID)}`,
    "PATCH",
    input.locale,
    input.csrf,
    { title_ar: input.titleAr, title_en: input.titleEn },
  );
  return requireResult(updated, input.locale);
}

export async function reorderSections(
  input: AuthoringInput & { courseID: string; revisionID: string; sectionIDs: string[] },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const revision = await authenticatedRequest<CourseRevisionWire>(
    `${path.revision(input.courseID, input.revisionID)}/sections/order`,
    "PATCH",
    input.locale,
    input.csrf,
    { section_ids: input.sectionIDs },
  );
  return requireResult(revision, input.locale);
}

export async function deleteSection(
  input: AuthoringInput & { courseID: string; revisionID: string; sectionID: string },
): Promise<void> {
  requireCSRF(input);
  await authenticatedRequest<unknown>(
    `${path.revision(input.courseID, input.revisionID)}/sections/${encodeURIComponent(input.sectionID)}`,
    "DELETE",
    input.locale,
    input.csrf,
  );
}

export async function addLesson(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    sectionID: string;
    titleAr: string;
    titleEn: string;
  },
): Promise<LessonWire> {
  requireCSRF(input);
  const created = await authenticatedRequest<LessonWire>(
    `${path.revision(input.courseID, input.revisionID)}/sections/${encodeURIComponent(input.sectionID)}/lessons`,
    "POST",
    input.locale,
    input.csrf,
    { title_ar: input.titleAr, title_en: input.titleEn },
  );
  return requireResult(created, input.locale);
}

export async function deleteLesson(
  input: AuthoringInput & { courseID: string; revisionID: string; lessonID: string },
): Promise<void> {
  requireCSRF(input);
  await authenticatedRequest<unknown>(
    `${path.revision(input.courseID, input.revisionID)}/lessons/${encodeURIComponent(input.lessonID)}`,
    "DELETE",
    input.locale,
    input.csrf,
  );
}

export async function reorderLessons(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    sectionID: string;
    lessonIDs: string[];
  },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const revision = await authenticatedRequest<CourseRevisionWire>(
    `${path.revision(input.courseID, input.revisionID)}/sections/${encodeURIComponent(input.sectionID)}/lessons/order`,
    "PATCH",
    input.locale,
    input.csrf,
    { lesson_ids: input.lessonIDs },
  );
  return requireResult(revision, input.locale);
}

/**
 * Attaches an Asset Version to a Lesson.
 *
 * The server re-validates that the Asset Version exists, is READY, and belongs
 * to a Course this Instructor owns; a successful response is the only evidence
 * that the Lesson now has a video.
 */
export async function setLessonVideo(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    lessonID: string;
    assetVersionID: string;
  },
): Promise<LessonWire> {
  requireCSRF(input);
  const updated = await authenticatedRequest<LessonWire>(
    `${path.revision(input.courseID, input.revisionID)}/lessons/${encodeURIComponent(input.lessonID)}/video`,
    "PUT",
    input.locale,
    input.csrf,
    { video_asset_version_id: input.assetVersionID },
  );
  return requireResult(updated, input.locale);
}

/**
 * Allows or withdraws anonymous public preview of one candidate Lesson's video.
 *
 * Candidate-only. The server locks the Course's editable candidate, so this can never change what
 * the live revision exposes: the flag becomes public when the candidate is approved and becomes
 * live, and not before.
 *
 * The server refuses to allow preview on a Lesson with no video, and reports that refusal as
 * `lesson-preview-needs-video` rather than silently coercing the value — an Instructor who was told
 * nothing would reasonably believe they had published a preview. READY is deliberately not
 * required: intent recorded while the video is still processing survives, and public playback fails
 * closed until it is READY.
 */
export async function setLessonPublicPreview(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    lessonID: string;
    allow: boolean;
  },
): Promise<LessonWire> {
  requireCSRF(input);
  const updated = await authenticatedRequest<LessonWire>(
    `${path.revision(input.courseID, input.revisionID)}/lessons/${encodeURIComponent(input.lessonID)}/public-preview`,
    "PUT",
    input.locale,
    input.csrf,
    { allow_public_preview: input.allow },
  );
  return requireResult(updated, input.locale);
}

/**
 * Attaches a READY, separately uploaded public-preview Asset Version to this
 * editable revision. The server proves kind, ownership, Course/revision origin
 * and scanner evidence; callers never send a Lesson or storage identifier.
 */
export async function setPublicPreview(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    assetVersionID: string;
  },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const revision = await authenticatedRequest<CourseRevisionWire>(
    `${path.revision(input.courseID, input.revisionID)}/preview`,
    "PUT",
    input.locale,
    input.csrf,
    { preview_asset_version_id: input.assetVersionID },
  );
  return requireResult(revision, input.locale);
}

/** Removes the preview from this editable revision without deleting bytes. */
export async function clearPublicPreview(
  input: AuthoringInput & { courseID: string; revisionID: string },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const revision = await authenticatedRequest<CourseRevisionWire>(
    `${path.revision(input.courseID, input.revisionID)}/preview`,
    "DELETE",
    input.locale,
    input.csrf,
  );
  return requireResult(revision, input.locale);
}

/**
 * Attaches a READY Asset Version to a Lesson as a downloadable file.
 *
 * The server re-validates the Asset Version's readiness and this Instructor's
 * ownership of the Course, so a successful response is the only evidence that
 * the Lesson now carries the file.
 */
export async function addLessonFile(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    lessonID: string;
    kind: LessonFileWire["kind"];
    assetVersionID: string;
    displayNameAr: string;
    displayNameEn: string;
  },
): Promise<LessonFileWire> {
  requireCSRF(input);
  const created = await authenticatedRequest<LessonFileWire>(
    `${path.revision(input.courseID, input.revisionID)}/lessons/${encodeURIComponent(input.lessonID)}/files`,
    "PUT",
    input.locale,
    input.csrf,
    {
      kind: input.kind,
      asset_version_id: input.assetVersionID,
      display_name_ar: input.displayNameAr,
      display_name_en: input.displayNameEn,
    },
  );
  return requireResult(created, input.locale);
}

/**
 * Detaches one file from a Lesson.
 *
 * The stored Asset Version is untouched: media versions are immutable, and
 * removing a file from a draft Lesson is a Course-authoring change, not a
 * deletion of bytes.
 */
export async function deleteLessonFile(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    lessonID: string;
    fileID: string;
  },
): Promise<void> {
  requireCSRF(input);
  await authenticatedRequest<unknown>(
    `${path.revision(input.courseID, input.revisionID)}/lessons/${encodeURIComponent(input.lessonID)}/files?file_id=${encodeURIComponent(input.fileID)}`,
    "DELETE",
    input.locale,
    input.csrf,
  );
}

/**
 * @deprecated D-119 retired submission for review; the server answers 409
 * `SUBMISSION_RETIRED`. Kept only so an older caller gets that named refusal.
 */
export async function submitCourseRevision(
  input: AuthoringInput & { courseID: string; revisionID: string },
): Promise<CourseWire> {
  requireCSRF(input);
  const submitted = await authenticatedRequest<CourseWire>(
    `${path.revision(input.courseID, input.revisionID)}/submit`,
    "POST",
    input.locale,
    input.csrf,
  );
  return requireResult(submitted, input.locale);
}

/**
 * Publishes one exact candidate revision of the Instructor's own Course, its
 * first publication included (D-119).
 *
 * No administrator approves anything first. The server still decides —
 * ownership, revision identity, completeness, media readiness, and the launch
 * price are all re-checked inside the publishing transaction.
 */
export async function publishCourseRevision(
  input: AuthoringInput & { courseID: string; revisionID: string },
): Promise<CourseWire> {
  requireCSRF(input);
  const published = await authenticatedRequest<CourseWire>(
    `${path.revision(input.courseID, input.revisionID)}/publish`,
    "POST",
    input.locale,
    input.csrf,
  );
  return requireResult(published, input.locale);
}

export type OwnedPriceChange = {
  id: string;
  course_id: string;
  section_id?: string | null;
  old_value_minor_units: number | null;
  new_value_minor_units: number;
  changed_by_account_id: string;
  reason: string;
  changed_at: string;
};

/**
 * Sets the owner's full-Course price (D-119). Live immediately for new purchase requests;
 * requests already waiting for payment keep the price they were quoted.
 */
export async function setOwnedCoursePrice(
  input: AuthoringInput & { courseID: string; priceMinorUnits: number; reason?: string },
): Promise<OwnedPriceChange> {
  requireCSRF(input);
  const change = await authenticatedRequest<OwnedPriceChange>(
    `${path.course(input.courseID)}/price`,
    "PUT",
    input.locale,
    input.csrf,
    { price_minor_units: input.priceMinorUnits, reason: input.reason ?? "" },
  );
  return requireResult(change, input.locale);
}

/** Sets the owner's price for one stable Section identity (D-119). */
export async function setOwnedSectionPrice(
  input: AuthoringInput & { courseID: string; sectionID: string; priceMinorUnits: number; reason?: string },
): Promise<OwnedPriceChange> {
  requireCSRF(input);
  const change = await authenticatedRequest<OwnedPriceChange>(
    `${path.course(input.courseID)}/sections/${encodeURIComponent(input.sectionID)}/price`,
    "PUT",
    input.locale,
    input.csrf,
    { price_minor_units: input.priceMinorUnits, reason: input.reason ?? "" },
  );
  return requireResult(change, input.locale);
}

export type SectionListing = {
  course_id: string;
  section_id: string;
  listed_for_sale: boolean;
  listing_updated_at?: string;
};

/** Lists or withdraws one Section for sale on its own (D-119). A Section needs a price first. */
export async function setOwnedSectionListing(
  input: AuthoringInput & { courseID: string; sectionID: string; listed: boolean },
): Promise<SectionListing> {
  requireCSRF(input);
  const listing = await authenticatedRequest<SectionListing>(
    `${path.course(input.courseID)}/sections/${encodeURIComponent(input.sectionID)}/listing`,
    "PUT",
    input.locale,
    input.csrf,
    { listed_for_sale: input.listed },
  );
  return requireResult(listing, input.locale);
}

export type LessonRelease = {
  course_id: string;
  lesson_id: string;
  release_state: LessonReleaseState;
  release_state_changed_at?: string;
};

/**
 * Releases, holds back, locks or unlocks one Lesson (D-119 item 6).
 *
 * A live action on the stable Lesson, not a revision edit: it applies to every Student the moment
 * the server accepts it, and is audited. The server alone decides which change is allowed — a
 * Lesson Students were already served can be locked but never held back again, and only a Lesson
 * Students were served can be locked — and reports a refusal by its violation code.
 */
export async function setLessonRelease(
  input: AuthoringInput & { courseID: string; lessonID: string; state: LessonReleaseState },
): Promise<LessonRelease> {
  requireCSRF(input);
  const release = await authenticatedRequest<LessonRelease>(
    `${path.course(input.courseID)}/lessons/${encodeURIComponent(input.lessonID)}/release`,
    "PUT",
    input.locale,
    input.csrf,
    { release_state: input.state },
  );
  return requireResult(release, input.locale);
}

/**
 * Moves one Lesson of an editable revision into another Section of the same revision (D-119 item 9).
 *
 * The Lesson keeps its identity, video, files, release state and every Student's progress; only
 * its Section and position change, and only in this revision. The server answers with the whole
 * canonical revision. A Section of another Course is never found, so a Lesson cannot leave its
 * Course.
 */
export async function moveLesson(
  input: AuthoringInput & { courseID: string; revisionID: string; lessonID: string; sectionID: string },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const revision = await authenticatedRequest<CourseRevisionWire>(
    `${path.revision(input.courseID, input.revisionID)}/lessons/${encodeURIComponent(input.lessonID)}/move`,
    "POST",
    input.locale,
    input.csrf,
    { section_id: input.sectionID },
  );
  return requireResult(revision, input.locale);
}

export type LessonArchive = { course_id: string; lesson_id: string; archived_at: string };

/**
 * Archives one published Lesson (D-119). Like release, a live action on the stable Lesson, not a
 * revision edit: immediate, audited and permanent. Students whose access predates it keep the
 * Lesson; nobody gains it afterwards. The server refuses archiving the Course's last Lesson that is
 * not archived (`LAST_LESSON`).
 */
export async function archiveLesson(
  input: AuthoringInput & { courseID: string; lessonID: string },
): Promise<LessonArchive> {
  requireCSRF(input);
  const archive = await authenticatedRequest<LessonArchive>(
    `${path.course(input.courseID)}/lessons/${encodeURIComponent(input.lessonID)}/archive`,
    "POST",
    input.locale,
    input.csrf,
  );
  return requireResult(archive, input.locale);
}

/** Renames one file of an editable revision in place: same stored file, new display names. */
export async function renameLessonFile(
  input: AuthoringInput & {
    courseID: string;
    revisionID: string;
    lessonID: string;
    fileID: string;
    displayNameAr: string;
    displayNameEn: string;
  },
): Promise<LessonFileWire> {
  requireCSRF(input);
  const file = await authenticatedRequest<LessonFileWire>(
    `${path.revision(input.courseID, input.revisionID)}/lessons/${encodeURIComponent(input.lessonID)}/files`,
    "PATCH",
    input.locale,
    input.csrf,
    { file_id: input.fileID, display_name_ar: input.displayNameAr, display_name_en: input.displayNameEn },
  );
  return requireResult(file, input.locale);
}

/** One revision Students were once served (D-119 item 11), newest first. */
export type PublishedRevision = {
  id: string;
  revision_number: number;
  live: boolean;
  published_at?: string;
  sections: number;
  lessons: number;
};

export type RestoreMode = "FULL_CONTENT" | "STRUCTURE_ONLY";

/** What a restore would do, computed by the server exactly as the restore computes it. */
export type RestorePreview = {
  source_revision_id: string;
  source_revision_number: number;
  mode: RestoreMode;
  sections: number;
  lessons: number;
  kept_lessons: number;
  moved_lessons: number;
  replaces_draft_changes: boolean;
};

export async function getCourseHistory(input: { courseID: string; locale: "ar" | "en" }): Promise<PublishedRevision[]> {
  const result = await authenticatedRequest<{ revisions: PublishedRevision[] }>(
    `${path.course(input.courseID)}/history`,
    "GET",
    input.locale,
  );
  return requireResult(result, input.locale).revisions ?? [];
}

export async function previewRestore(
  input: AuthoringInput & { courseID: string; sourceRevisionID: string; mode: RestoreMode },
): Promise<RestorePreview> {
  requireCSRF(input);
  const preview = await authenticatedRequest<RestorePreview>(
    `${path.course(input.courseID)}/history/restore-preview`,
    "POST",
    input.locale,
    input.csrf,
    { source_revision_id: input.sourceRevisionID, mode: input.mode },
  );
  return requireResult(preview, input.locale);
}

/**
 * Rewrites the draft from a published revision (D-119 item 11). Only the draft changes; prices,
 * access, release and lock states and progress are never touched, and every published Lesson stays.
 */
export async function restoreRevision(
  input: AuthoringInput & { courseID: string; sourceRevisionID: string; mode: RestoreMode },
): Promise<CourseRevisionWire> {
  requireCSRF(input);
  const revision = await authenticatedRequest<CourseRevisionWire>(
    `${path.course(input.courseID)}/history/restore`,
    "POST",
    input.locale,
    input.csrf,
    { source_revision_id: input.sourceRevisionID, mode: input.mode },
  );
  return requireResult(revision, input.locale);
}

/** One Lesson the revision places in a different Section than the published Course does. */
export type LessonMoveImpact = {
  lesson_id: string;
  from_section_id: string;
  to_section_id: string;
  /** Students who own the previous Section and keep this Lesson once the revision is published. */
  kept_for_students: number;
};

/** What publishing the revision's moves would do. Counts only; no Student is named. */
export async function getMoveImpact(
  input: { courseID: string; revisionID: string; locale: "ar" | "en" },
): Promise<LessonMoveImpact[]> {
  const result = await authenticatedRequest<{ moves: LessonMoveImpact[] }>(
    `${path.revision(input.courseID, input.revisionID)}/move-impact`,
    "GET",
    input.locale,
  );
  return requireResult(result, input.locale).moves ?? [];
}

/** Another Course of the owner a Lesson may be copied to, with its draft (or live) Sections. */
export type CopyTarget = {
  course_id: string;
  title_ar: string;
  title_en: string;
  sections: { section_id: string; title_ar: string; title_en: string }[];
};

export type LessonCopyMode = "STRUCTURE_ONLY" | "FULL_LESSON";

/** The Lesson a copy created in the destination draft (D-119 item 10). */
export type LessonCopy = {
  source_course_id: string;
  source_lesson_id: string;
  target_course_id: string;
  target_revision_id: string;
  lesson_id: string;
  mode: LessonCopyMode;
  /** Media objects being duplicated in the background; the Lesson publishes only once each is ready. */
  media_copies: number;
  /** Source media that was not finished, so not copied. */
  media_skipped: number;
};

export async function getCopyTargets(input: { courseID: string; locale: "ar" | "en" }): Promise<CopyTarget[]> {
  const result = await authenticatedRequest<{ targets: CopyTarget[] }>(
    `${path.course(input.courseID)}/copy-targets`,
    "GET",
    input.locale,
  );
  return requireResult(result, input.locale).targets ?? [];
}

/**
 * Copies one Lesson into a Section of another Course the owner holds. The copy is a new Lesson in
 * that Course's draft; it carries no Students, access or progress.
 */
export async function copyLesson(
  input: AuthoringInput & {
    courseID: string;
    lessonID: string;
    targetCourseID: string;
    targetSectionID: string;
    mode: LessonCopyMode;
  },
): Promise<LessonCopy> {
  requireCSRF(input);
  const copied = await authenticatedRequest<LessonCopy>(
    `${path.course(input.courseID)}/lessons/${encodeURIComponent(input.lessonID)}/copy`,
    "POST",
    input.locale,
    input.csrf,
    { target_course_id: input.targetCourseID, target_section_id: input.targetSectionID, mode: input.mode },
  );
  return requireResult(copied, input.locale);
}

export { getOwnedCourses, getOwnedCourseDetail } from "./catalog";
export type {
  CourseRevisionWire,
  LessonFileWire,
  LessonReleaseState,
  LessonWire,
  OwnedCourseSummary,
  SectionWire,
} from "./catalog";
