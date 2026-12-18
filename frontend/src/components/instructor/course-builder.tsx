"use client";

import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useLocale } from "@/lib/i18n/locale-provider";
import { TaxonomyAssignmentPanel } from "./taxonomy-assignment-panel";
import type { AcademicSubjectSelection } from "./academic-subject-picker";
import { AcademicCourseContextPanel } from "./academic-course-context";
import { LessonVideoUpload } from "./lesson-video-upload";
import { PublicPreviewUpload } from "./public-preview-upload";
import { LessonPreviewGuidance } from "./lesson-preview-guidance";
import { FreePreviewLessons } from "./free-preview-lessons";
import { LessonResourceUpload } from "./lesson-resource-upload";
import { ChangeRequestNotice } from "./change-request-notice";
import { editsPublishedCourse, publicationMode, revisionWorkflow } from "./revision-workflow";
import { EditingPublishedNotice, RevisionWorkflowPanel } from "./revision-workflow-panel";
import {
  addLesson,
  addSection,
  createCandidateRevision,
  createCourse,
  deleteLesson,
  deleteSection,
  getOwnedCourseDetail,
  getOwnedCourses,
  setCourseSubject,
  setRevisionAudience,
  resetRevisionAudience,
  publishCourseRevision,
  setOwnedCoursePrice,
  setOwnedSectionPrice,
  setOwnedSectionListing,
  reorderLessons,
  reorderSections,
  updateCourseRevision,
  type CourseWire,
} from "@/lib/api/authoring";
import { isAcademicCourse } from "@/lib/api/catalog";
import { describeApiError } from "@/lib/api/api-error";
import { currentCSRFToken } from "@/lib/identity/session";
import { createSubjectRequest } from "@/lib/api/subject-requests";
import { CourseRoster } from "./course-roster";
import { InstructorCourseGrid, courseBadge } from "./instructor-course-grid";
import { Breadcrumbs } from "@/components/layout/breadcrumbs";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { V3Badge } from "@/components/v3/v3-badge";
import { Eye, MoreHorizontal, Plus, Rocket } from "lucide-react";
import { useRouter } from "next/navigation";
import { courseDisplayTitle, courseStanding } from "./course-standing";
import { CoursePricingEditor } from "./course-pricing-editor";
import { NewCourseForm } from "./new-course-form";
import { SubmissionPanel } from "./submission-panel";
import { mediaGuidance } from "./course-builder-guidance-state";
import { SubmittedCourseSummary } from "./submitted-course-summary";
import { describeSubmissionRejection } from "./submission-readiness";
import { VersionHistoryPanel } from "./version-history-panel";
import { CurriculumBuilder } from "./curriculum-builder";
import { orderLessons, orderSections, persistOptimisticOrder, replaceEditableRevision } from "./curriculum-order";
import { authoringPlan, type AuthoringSectionKey } from "./authoring-plan";
import {
  AuthoringAdvanceOn,
  AuthoringContinue,
  AuthoringWorkflow,
} from "./authoring-workflow";
import { AuthoringSaveStateLine, type AuthoringSaveState } from "./authoring-save-state";
import { ErrorState } from "@/components/common/error-state";
import { EmptyState } from "@/components/common/empty-state";
import {
  WorkspacePage,
  WorkspacePageHeader,
} from "@/components/layout/workspace-page";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

/**
 * Instructor Course Authoring Studio.
 *
 * Every Course, Section, and Lesson rendered here comes from the Go API and is
 * written back through it. The component holds no persisted authored content of
 * its own: successful commands either install the server's canonical response or
 * re-read the owned-Course graph, so a page reload produces the same content.
 */
const STUDY_YEARS = ["PREP", "YEAR_1", "YEAR_2", "YEAR_3", "YEAR_4"] as const;

import { CourseThumbnailUpload } from "./course-thumbnail-upload";
import { useUploadManager } from "./upload-manager-provider";

export function CourseBuilder({ initialCourseID }: { initialCourseID?: string } = {}) {
  const { locale, t } = useLocale();
  const router = useRouter();
  const [stepJump, setStepJump] = useState<{ step: AuthoringSectionKey; token: number }>({ step: "REVIEW", token: 0 });

  // A Course created on My courses opens here; the creation notice crosses the navigation in the
  // address once and is then taken out of it.
  useEffect(() => {
    if (!initialCourseID) return;
    const params = new URLSearchParams(window.location.search);
    const created = params.get("created");
    if (created !== "subject" && created !== "request") return;
    const details = t.instructor.details;
    setNotice(`${created === "subject" ? details.created : details.createdWithRequest} ${t.courseThumbnail.createNote}`);
    params.delete("created");
    const search = params.toString();
    window.history.replaceState(null, "", `${window.location.pathname}${search ? `?${search}` : ""}${window.location.hash}`);
  }, [initialCourseID, t]);

  const [courses, setCourses] = useState<CourseWire[]>([]);
  const [selectedCourseID, setSelectedCourseID] = useState<string | null>(null);
  const [showRoster, setShowRoster] = useState(false);
  // The roster belongs to the Course it was opened for; another Course starts with it closed.
  useEffect(() => setShowRoster(false), [selectedCourseID]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [initialCourseNotFound, setInitialCourseNotFound] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [orderState, setOrderState] = useState<"IDLE" | "SAVING" | "SAVED" | "FAILED">("IDLE");
  const [orderError, setOrderError] = useState<string | null>(null);
  const orderRequestInFlight = useRef(false);
  const [thumbnailBlocked, setThumbnailBlocked] = useState<Record<string, boolean>>({});

  // A submission rejection is reported twice: once in the page-level error
  // region, and once beside the Submit control itself. The founder's manual
  // test clicked Submit near the bottom of a long page, saw nothing change,
  // and read the click as a no-op — the server's reason was rendered far
  // above the viewport. The second region is focused on failure so the reason
  // is where the click was.
  const [submitRejection, setSubmitRejection] = useState<
    { reasons: string[]; detail?: string | null } | null
  >(null);

  const [isCreating, setIsCreating] = useState(false);
  // "New course" on the overview opens My courses with its creation form showing, once.
  useEffect(() => {
    if (initialCourseID) return;
    const params = new URLSearchParams(window.location.search);
    if (params.get("new") !== "1") return;
    setIsCreating(true);
    params.delete("new");
    const search = params.toString();
    window.history.replaceState(null, "", `${window.location.pathname}${search ? `?${search}` : ""}${window.location.hash}`);
  }, [initialCourseID]);
  const [newTitleAr, setNewTitleAr] = useState("");
  const [newTitleEn, setNewTitleEn] = useState("");
  const [newDescAr, setNewDescAr] = useState("");
  const [newDescEn, setNewDescEn] = useState("");
  // The academic identity of the Course being created. A Course cannot be
  // created without it (D-093 §1), so Create stays disabled until it is present.
  const [newAcademic, setNewAcademic] = useState<AcademicSubjectSelection | null>(null);
  const [newInstitutionID, setNewInstitutionID] = useState("");
  const [requestingMissingSubject, setRequestingMissingSubject] = useState(false);
  const [requestedCode, setRequestedCode] = useState("");
  const [requestedTitleAr, setRequestedTitleAr] = useState("");
  const [requestedTitleEn, setRequestedTitleEn] = useState("");
  const [requestedNote, setRequestedNote] = useState("");

  const [detailTitleAr, setDetailTitleAr] = useState("");
  const [detailTitleEn, setDetailTitleEn] = useState("");
  const [detailDescAr, setDetailDescAr] = useState("");
  const [detailDescEn, setDetailDescEn] = useState("");

  const [detailStudyYear, setDetailStudyYear] = useState("");

  /**
   * Save feedback for the course-details form.
   *
   * `SAVED` is set from the resolved server call and nothing else, and "unsaved" is *derived* by
   * comparing the form against the revision the server returned rather than tracked as a flag, so
   * the studio cannot claim a state the server has not reached.
   */
  const [detailsOutcome, setDetailsOutcome] = useState<"NONE" | "SAVING" | "SAVED" | "FAILED">(
    "NONE",
  );
  /** Incremented when the server accepts a details save; the disclosure advances once per step. */
  const [basicsAdvanceToken, setBasicsAdvanceToken] = useState(0);

  const [secTitleAr, setSecTitleAr] = useState("");
  const [secTitleEn, setSecTitleEn] = useState("");
  const [lessonDrafts, setLessonDrafts] = useState<Record<string, { ar: string; en: string }>>({});

  const selectedCourse = useMemo(
    () => courses.find((course) => course.id === selectedCourseID) ?? null,
    [courses, selectedCourseID],
  );
  const revision = selectedCourse?.editable_revision ?? selectedCourse?.live_revision ?? null;
  const sections = revision?.sections ?? [];
  const workflow = revisionWorkflow(selectedCourse);
  // D-097: which act the primary control performs. Read from the same durable
  // fact the server reads, so the studio never offers the wrong one.
  const publication = publicationMode(selectedCourse);
  const standing = courseStanding(selectedCourse);
  const editingPublished = editsPublishedCourse(selectedCourse);


  const loadCourses = useCallback(
    async (preferCourseID?: string) => {
      const owned = await getOwnedCourses(locale);
      setCourses(owned as CourseWire[]);
      if (preferCourseID && !owned.some((course) => course.id === preferCourseID)) {
        if (preferCourseID === initialCourseID) setInitialCourseNotFound(true);
        setSelectedCourseID(null);
        return;
      }
      setInitialCourseNotFound(false);
      setSelectedCourseID((current) => {
        const target = preferCourseID ?? current;
        if (target && owned.some((course) => course.id === target)) return target;
        return owned[0]?.id ?? null;
      });
    },
    [initialCourseID, locale],
  );

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    loadCourses(initialCourseID)
      .catch((cause: unknown) => {
        if (!cancelled) setError(describeApiError(cause, locale));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [loadCourses, locale, initialCourseID]);

  // The revision editor mirrors the selected server revision. It is reset from
  // the server on every selection change so an abandoned edit cannot leak into
  // the next Course.
  useEffect(() => {
    setDetailTitleAr(revision?.title_ar ?? "");
    setDetailTitleEn(revision?.title_en ?? "");
    setDetailDescAr(revision?.description_ar ?? "");
    setDetailDescEn(revision?.description_en ?? "");
    setDetailStudyYear(revision?.study_year ?? "");
    setDetailsOutcome("NONE");
  }, [
    revision?.id,
    revision?.title_ar,
    revision?.title_en,
    revision?.description_ar,
    revision?.description_en,
    revision?.study_year,
  ]);

  /** Re-reads one Course from the server and replaces it in the list. */
  const refreshSelectedCourse = useCallback(async () => {
    if (!selectedCourseID) return;
    const detail = (await getOwnedCourseDetail(selectedCourseID, locale)) as CourseWire;
    setCourses((current) => current.map((course) => (course.id === detail.id ? detail : course)));
  }, [locale, selectedCourseID]);

  // A video the workspace upload queue selected, or that finished processing, changes this draft
  // whichever builder step is open.
  const onUploadChangedCourse = useUploadManager()?.onCourseChanged;
  useEffect(() => {
    if (!onUploadChangedCourse) return;
    return onUploadChangedCourse((courseID) => {
      if (courseID === selectedCourseID) void refreshSelectedCourse().catch(() => undefined);
    });
  }, [onUploadChangedCourse, selectedCourseID, refreshSelectedCourse]);

  const requireCSRF = (): string | null => {
    const csrf = currentCSRFToken();
    if (!csrf) {
      setError(instructor.media.csrfMissing);
      return null;
    }
    return csrf;
  };

  /** Runs one authoring command with a single busy flag, so a double click cannot issue it twice. */
  const command = async (
    action: (csrf: string) => Promise<void>,
    options?: { onFailure?: (message: string, cause: unknown) => boolean | void },
  ) => {
    const csrf = requireCSRF();
    if (!csrf || busy) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await action(csrf);
    } catch (cause) {
      // The server's own reason, verbatim from `describeApiError`, including every submission
      // violation code. A handler may claim the failure by returning true — submission does,
      // because it renders the same refusal in the Instructor's language beside the control that
      // produced it, and showing the raw `CODE · lesson:<uuid>` join as well would put back
      // exactly the identifiers this surface no longer asks anyone to read.
      const message = describeApiError(cause, locale);
      const handled = options?.onFailure?.(message, cause) === true;
      if (!handled) setError(message);
    } finally {
      setBusy(false);
    }
  };

  /**
   * Begins a new revision of a published Course.
   *
   * The server is idempotent here — it returns any existing active candidate rather than cloning a
   * second one — so a double click or a reload cannot fork the Course. On failure `command` surfaces
   * the server's own reason and nothing local is mutated, so the Instructor is never left believing
   * a revision exists when it does not.
   */
  const handleStartRevision = () => {
    if (!selectedCourse) return;
    void command(async (csrf) => {
      await createCandidateRevision({ courseID: selectedCourse.id, locale, csrf });
      await loadCourses(selectedCourse.id);
      setNotice(t.instructor.revision.editingPublishedTitle);
    });
  };

  const handleCreateCourse = (event: React.FormEvent) => {
    event.preventDefault();
    if (!newTitleAr || !newTitleEn) return;
    // A Course is created on the Academic Catalog model or not at all. There is
    // no legacy creation path in the ordinary UI after T4-B.
    const academic = newAcademic;
    const validRequest = requestingMissingSubject && newInstitutionID && requestedTitleAr && requestedTitleEn;
    if (!academic && !validRequest) return;
    void command(async (csrf) => {
      const created = await createCourse({
        titleAr: newTitleAr,
        titleEn: newTitleEn,
        descriptionAr: newDescAr,
        descriptionEn: newDescEn,
        institutionID: academic?.institutionID ?? newInstitutionID,
        subjectID: academic?.subject.id,
        locale,
        csrf,
      });
      if (!academic) {
        await createSubjectRequest({
          institutionID: newInstitutionID,
          courseID: created.id,
          proposedOfficialCode: requestedCode,
          proposedTitleAr: requestedTitleAr,
          proposedTitleEn: requestedTitleEn,
          note: requestedNote,
          locale,
          csrf,
        });
      }
      await loadCourses(created.id);
      setNewTitleAr("");
      setNewTitleEn("");
      setNewDescAr("");
      setNewDescEn("");
      setNewAcademic(null);
      setNewInstitutionID("");
      setRequestingMissingSubject(false);
      setRequestedCode("");
      setRequestedTitleAr("");
      setRequestedTitleEn("");
      setRequestedNote("");
      setIsCreating(false);
      setNotice(`${academic ? details.created : details.createdWithRequest} ${t.courseThumbnail.createNote}`);
      // Choosing a Course happens once; everything after that happens in its builder (D-119 item 13).
      if (!initialCourseID) {
        router.push(
          `/${locale}/instructor/courses/${encodeURIComponent(created.id)}?step=basics&created=${academic ? "subject" : "request"}`,
        );
      }
    });
  };

  /**
   * Corrects the canonical Subject of an Academic Course that has never been
   * published. The server owns every lifecycle rule; a refusal is reported the
   * same way any other command failure is.
   */
  const handleChangeSubject = (subjectID: string) => {
    if (!selectedCourse) return;
    void command(async (csrf) => {
      await setCourseSubject({ courseID: selectedCourse.id, subjectID, locale, csrf });
      await refreshSelectedCourse();
      setNotice(instructor.academic.changed);
    });
  };

  const handleRequestSubject = async (input: {
    proposedOfficialCode?: string;
    proposedTitleAr: string;
    proposedTitleEn: string;
    note?: string;
  }): Promise<boolean> => {
    if (!selectedCourse?.institution_id || busy) return false;
    const csrf = requireCSRF();
    if (!csrf) return false;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await createSubjectRequest({
        institutionID: selectedCourse.institution_id,
        courseID: selectedCourse.id,
        ...input,
        locale,
        csrf,
      });
      await refreshSelectedCourse();
      setNotice(details.subjectRequestSent);
      return true;
    } catch (cause) {
      setError(describeApiError(cause, locale));
      return false;
    } finally {
      setBusy(false);
    }
  };

  const handleCustomizeAudience = (programIDs: string[]) => {
    if (!selectedCourse || !revision?.id) return;
    void command(async (csrf) => {
      await setRevisionAudience({
        courseID: selectedCourse.id,
        revisionID: revision.id!,
        programIDs,
        locale,
        csrf,
      });
      await refreshSelectedCourse();
      setNotice(instructor.academic.audienceCustomized);
    });
  };

  const handleResetAudience = () => {
    if (!selectedCourse || !revision?.id) return;
    void command(async (csrf) => {
      await resetRevisionAudience({ courseID: selectedCourse.id, revisionID: revision.id!, locale, csrf });
      await refreshSelectedCourse();
      setNotice(instructor.academic.audienceReset);
    });
  };

  const handleSaveRevision = (event: React.FormEvent) => {
    event.preventDefault();
    if (!selectedCourse || !revision?.id) return;
    setDetailsOutcome("SAVING");
    void command(async (csrf) => {
      await updateCourseRevision({
        courseID: selectedCourse.id,
        revisionID: revision.id!,
        titleAr: detailTitleAr,
        titleEn: detailTitleEn,
        descriptionAr: detailDescAr,
        descriptionEn: detailDescEn,
        // Omitted entirely for an Academic Course: its identity is the
        // Course-level Subject, and the server refuses the legacy vocabulary.
        majorTermID: isAcademicCourse(selectedCourse) ? undefined : revision.major_term_id,
        subjectTermID: isAcademicCourse(selectedCourse) ? undefined : revision.subject_term_id,
        studyYear: isAcademicCourse(selectedCourse) ? undefined : detailStudyYear,
        locale,
        csrf,
      });
      await refreshSelectedCourse();
      setNotice(details.saved);
      setDetailsOutcome("SAVED");
      // The disclosure advances only from here: after an intentional submit that the server
      // accepted. Nothing about focus, blur or typing reaches this line.
      setBasicsAdvanceToken((token) => token + 1);
    }, {
      onFailure: () => {
        setDetailsOutcome("FAILED");
        return false;
      },
    });
  };

  const handleAddSection = (event: React.FormEvent) => {
    event.preventDefault();
    if (!selectedCourse || !revision?.id || !secTitleAr || !secTitleEn) return;
    void command(async (csrf) => {
      await addSection({
        courseID: selectedCourse.id,
        revisionID: revision.id!,
        titleAr: secTitleAr,
        titleEn: secTitleEn,
        locale,
        csrf,
      });
      await refreshSelectedCourse();
      setSecTitleAr("");
      setSecTitleEn("");
    });
  };

  const handleDeleteSection = (sectionID: string) => {
    if (!selectedCourse || !revision?.id) return;
    void command(async (csrf) => {
      await deleteSection({
        courseID: selectedCourse.id,
        revisionID: revision.id!,
        sectionID,
        locale,
        csrf,
      });
      await refreshSelectedCourse();
    });
  };

  const handleAddLesson = (event: React.FormEvent, sectionID: string) => {
    event.preventDefault();
    if (!selectedCourse || !revision?.id) return;
    const draft = lessonDrafts[sectionID];
    if (!draft?.ar || !draft?.en) return;
    void command(async (csrf) => {
      await addLesson({
        courseID: selectedCourse.id,
        revisionID: revision.id!,
        sectionID,
        titleAr: draft.ar,
        titleEn: draft.en,
        locale,
        csrf,
      });
      await refreshSelectedCourse();
      setLessonDrafts((current) => ({ ...current, [sectionID]: { ar: "", en: "" } }));
    });
  };

  const handleDeleteLesson = (lessonID: string) => {
    if (!selectedCourse || !revision?.id) return;
    void command(async (csrf) => {
      await deleteLesson({
        courseID: selectedCourse.id,
        revisionID: revision.id!,
        lessonID,
        locale,
        csrf,
      });
      await refreshSelectedCourse();
    });
  };

  const handleReorderSections = async (sectionIDs: string[], movedSectionID: string) => {
    if (!selectedCourse || !revision?.id || orderRequestInFlight.current) return;
    const csrf = requireCSRF();
    if (!csrf) return;
    const before = revision;
    orderRequestInFlight.current = true;
    setOrderState("SAVING");
    setOrderError(null);
    try {
      await persistOptimisticOrder({
        before,
        optimistic: { ...before, sections: orderSections(before.sections ?? [], sectionIDs) },
        apply: (canonical) => setCourses((current) => replaceEditableRevision(current, selectedCourse.id, canonical)),
        persist: () => reorderSections({
          courseID: selectedCourse.id, revisionID: revision.id!, sectionIDs, locale, csrf,
        }),
      });
      setOrderState("SAVED");
    } catch (cause) {
      setOrderError(describeApiError(cause, locale));
      setOrderState("FAILED");
    } finally {
      orderRequestInFlight.current = false;
      requestAnimationFrame(() => document.getElementById(`section-drag-handle-${movedSectionID}`)?.focus());
    }
  };

  const handleReorderLessons = async (sectionID: string, lessonIDs: string[], movedLessonID: string) => {
    if (!selectedCourse || !revision?.id || orderRequestInFlight.current) return;
    const section = (revision.sections ?? []).find((candidate) => candidate.id === sectionID);
    if (!section) return;
    const csrf = requireCSRF();
    if (!csrf) return;
    const before = revision;
    const optimisticSections = (before.sections ?? []).map((candidate) =>
      candidate.id === sectionID ? orderLessons(candidate, lessonIDs) : candidate,
    );
    orderRequestInFlight.current = true;
    setOrderState("SAVING");
    setOrderError(null);
    try {
      await persistOptimisticOrder({
        before,
        optimistic: { ...before, sections: optimisticSections },
        apply: (canonical) => setCourses((current) => replaceEditableRevision(current, selectedCourse.id, canonical)),
        persist: () => reorderLessons({
          courseID: selectedCourse.id, revisionID: revision.id!, sectionID, lessonIDs, locale, csrf,
        }),
      });
      setOrderState("SAVED");
    } catch (cause) {
      setOrderError(describeApiError(cause, locale));
      setOrderState("FAILED");
    } finally {
      orderRequestInFlight.current = false;
      requestAnimationFrame(() => document.getElementById(`lesson-drag-handle-${movedLessonID}`)?.focus());
    }
  };

  /** Saves one of the owner's prices; `sectionID` null is the full-course price. */
  const handleSectionListing = (sectionID: string, listed: boolean) => {
    if (!selectedCourse) return;
    void command(async (csrf) => {
      await setOwnedSectionListing({ courseID: selectedCourse.id, sectionID, listed, locale, csrf });
      await loadCourses(selectedCourse.id);
      await refreshSelectedCourse();
      setNotice(listed ? instructor.price.listed : instructor.price.unlisted);
    });
  };

  const handleSavePrice = (sectionID: string | null, fils: number) => {
    if (!selectedCourse) return;
    void command(async (csrf) => {
      if (sectionID === null) {
        await setOwnedCoursePrice({ courseID: selectedCourse.id, priceMinorUnits: fils, locale, csrf });
      } else {
        await setOwnedSectionPrice({ courseID: selectedCourse.id, sectionID, priceMinorUnits: fils, locale, csrf });
      }
      await loadCourses(selectedCourse.id);
      await refreshSelectedCourse();
      setNotice(instructor.price.saved);
    });
  };

  /*
    One control, one act (D-119). The Instructor publishes every revision of their own course, its
    first publication included; the server re-checks everything inside the publishing transaction.
    Only the words differ between a first publication and a later one.
  */
  const handleSubmit = () => {
    if (!selectedCourse || !revision?.id || thumbnailBlocked[revision.id]) return;
    const firstPublication = publication === "FIRST_PUBLICATION";
    setSubmitRejection(null);
    void command(
      async (csrf) => {
        await publishCourseRevision({
          courseID: selectedCourse.id,
          revisionID: revision.id!,
          locale,
          csrf,
        });
        await loadCourses(selectedCourse.id);
        await refreshSelectedCourse();
        setNotice(
          firstPublication ? instructor.submission.firstPublished : instructor.submission.published,
        );
      },
      {
        /*
          A submission rejection is the one server failure an Instructor is expected to act on
          themselves, so it is translated rather than passed through. `describeApiError` renders
          each violation as `CODE · lesson:<uuid>`, which names an object by an identifier that
          appears nowhere in the product.
        */
        onFailure: (message, cause): boolean => {
          const translated = describeSubmissionRejection(
            cause,
            (code) =>
              instructor.submission.violation[
                code as keyof typeof instructor.submission.violation
              ],
          );
          setSubmitRejection(
            translated
              ? {
                  reasons: translated.reasons,
                  // The raw server text is kept only when something in it was not understood.
                  detail: translated.hasUntranslated ? message : null,
                }
              : { reasons: [], detail: message },
          );
          return true;
        },
      },
    );
  };

  /**
   * A Course's name, never its database key. The previous fallback printed `course.id` when no
   * revision was expanded, which put a bare UUID in the heading of the Instructor's own studio.
   */
  const courseTitle = (course: CourseWire) =>
    courseDisplayTitle(course, locale, t.instructor.courses.untitled);

  const instructor = t.instructor;
  const studio = instructor.studio;
  const v3 = instructor.v3;
  const headerBadge = courseBadge(standing.stage, v3);
  const liveNumber = selectedCourse?.live_revision?.revision_number;
  const draftNumber = selectedCourse?.editable_revision?.revision_number;
  const revisionInfo = selectedCourse?.live_revision_id
    ? [
        liveNumber ? v3.liveRevision.replace("{n}", String(liveNumber)) : v3.statusLive,
        selectedCourse.editable_revision && draftNumber ? v3.draftRevision.replace("{n}", String(draftNumber)) : null,
      ]
        .filter(Boolean)
        .join(" · ")
    : v3.neverPublished;
  const details = instructor.details;
  const authoring = instructor.authoring;

  /**
   * Whether the details form differs from the revision the server last returned.
   *
   * Derived, not tracked. An "edited" flag has to be cleared by every path that saves, and the one
   * that forgets leaves a studio permanently claiming unsaved work — or worse, claiming none.
   */
  const detailsDirty =
    Boolean(revision) &&
    (detailTitleAr !== (revision?.title_ar ?? "") ||
      detailTitleEn !== (revision?.title_en ?? "") ||
      detailDescAr !== (revision?.description_ar ?? "") ||
      detailDescEn !== (revision?.description_en ?? "") ||
      detailStudyYear !== (revision?.study_year ?? ""));

  const saveState: AuthoringSaveState =
    detailsOutcome === "SAVING"
      ? "SAVING"
      : detailsOutcome === "FAILED"
        ? "FAILED"
        : detailsDirty
          ? "UNSAVED"
          : detailsOutcome === "SAVED"
            ? "SAVED"
            : "IDLE";

  /*
    The one unsaved-work protection, and deliberately the smallest one that is honest: the browser's
    own prompt, raised only while the form genuinely differs from the server's copy. Nothing is
    cached, nothing is written to local storage, and no course content leaves the tab — a draft
    cache would be a second source of truth for authored material that the server does not know
    about, which is a larger problem than the one it solves.
  */
  useEffect(() => {
    if (!detailsDirty) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [detailsDirty]);

  const untitled = useCallback(
    (kind: "section" | "lesson", position: number) =>
      kind === "section"
        ? `${instructor.submission.untitledSection} ${position}`
        : `${instructor.submission.untitledLesson} ${position}`,
    [instructor.submission],
  );

  const revisionID = revision?.id ?? null;
  const plan = useMemo(
    () =>
      selectedCourse && revisionID
        ? authoringPlan(selectedCourse, locale, untitled, {
            thumbnailUnresolved: Boolean(thumbnailBlocked[revisionID]),
          })
        : null,
    [selectedCourse, revisionID, locale, untitled, thumbnailBlocked],
  );

  /** Whether the authoring workflow owns this course's panels on this render. */
  const editableWorkflow = Boolean(revisionID && standing.editable && plan);

  if (initialCourseNotFound) {
    return (
      <WorkspacePage className="space-y-8">
        <WorkspacePageHeader title={studio.title} description={studio.intro} />
        <EmptyState title={instructor.courses.notFoundTitle} description={instructor.courses.notFoundBody} />
      </WorkspacePage>
    );
  }

  if (!initialCourseID) {
    return (
      <WorkspacePage>
        <WorkspacePageHeader
          breadcrumb={
            <Breadcrumbs
              locale={locale}
              label={t.nav.breadcrumb}
              className=""
              items={[{ label: v3.crumbInstructor, href: `/${locale}/instructor` }, { label: v3.coursesTitle }]}
            />
          }
          title={v3.coursesTitle}
          description={v3.coursesLead}
          actions={
            <Button
              type="button"
              id="course-builder"
              variant={isCreating ? "outline" : "default"}
              aria-expanded={isCreating}
              aria-controls="new-course-form"
              onClick={() => setIsCreating(!isCreating)}
              data-testid="toggle-new-course"
            >
              {isCreating ? null : <Plus className="size-[18px]" aria-hidden />}
              {isCreating ? studio.cancelNewCourse : v3.newCourse}
            </Button>
          }
        />
    {error && (
      <ErrorState testID="authoring-error" title={studio.actionFailed} detail={error} />
    )}
    {notice && (
      <div data-testid="authoring-notice">
        <Alert tone="success" title={notice} />
      </div>
    )}

    {/*
      Legacy taxonomy compatibility (D-093 §6).

      This panel edits major_term_id / subject_term_id / study_year, which only
      a LEGACY_TAXONOMY Course carries. It stays mounted until T5 migrates the
      existing Courses that still depend on it, and it disappears entirely once
      an Instructor owns no legacy Course. The server refuses these fields on an
      Academic Course regardless of what is rendered, so this is presentation,
      not the control.
    */}
    {courses.some((course) => !isAcademicCourse(course)) && (
      <TaxonomyAssignmentPanel courses={courses} labels={instructor.legacyTaxonomy} />
    )}

    {isCreating && (
      <NewCourseForm
        draft={{
          titleAr: newTitleAr,
          titleEn: newTitleEn,
          descriptionAr: newDescAr,
          descriptionEn: newDescEn,
          requestedCode,
          requestedTitleAr,
          requestedTitleEn,
          requestedNote,
        }}
        onDraftChange={(patch) => {
          if (patch.titleAr !== undefined) setNewTitleAr(patch.titleAr);
          if (patch.titleEn !== undefined) setNewTitleEn(patch.titleEn);
          if (patch.descriptionAr !== undefined) setNewDescAr(patch.descriptionAr);
          if (patch.descriptionEn !== undefined) setNewDescEn(patch.descriptionEn);
          if (patch.requestedCode !== undefined) setRequestedCode(patch.requestedCode);
          if (patch.requestedTitleAr !== undefined) setRequestedTitleAr(patch.requestedTitleAr);
          if (patch.requestedTitleEn !== undefined) setRequestedTitleEn(patch.requestedTitleEn);
          if (patch.requestedNote !== undefined) setRequestedNote(patch.requestedNote);
        }}
        academic={newAcademic}
        onAcademicChange={(selection) => {
          setNewAcademic(selection);
          if (selection) setRequestingMissingSubject(false);
        }}
        onInstitutionChange={(institutionID) => {
          setNewInstitutionID(institutionID);
          setRequestingMissingSubject(false);
        }}
        requestingMissingSubject={requestingMissingSubject}
        onRequestMissing={() => setRequestingMissingSubject(true)}
        institutionID={newInstitutionID}
        busy={busy}
        labels={details}
        onSubmit={handleCreateCourse}
      />
    )}

        <div className={isCreating ? "mt-6" : undefined}>
          <InstructorCourseGrid
            courses={courses}
            loading={loading}
            onCreate={() => setIsCreating(true)}
            labels={instructor.courses}
            v3={v3}
            standingLabels={instructor.standing}
          />
        </div>
      </WorkspacePage>
    );
  }

  return (
    <WorkspacePage>
      {error && (
        <ErrorState testID="authoring-error" title={studio.actionFailed} detail={error} />
      )}
      {notice && (
        <div data-testid="authoring-notice">
          <Alert tone="success" title={notice} />
        </div>
      )}

      {/*
        Legacy taxonomy compatibility (D-093 §6).

        This panel edits major_term_id / subject_term_id / study_year, which only
        a LEGACY_TAXONOMY Course carries. It stays mounted until T5 migrates the
        existing Courses that still depend on it, and it disappears entirely once
        an Instructor owns no legacy Course. The server refuses these fields on an
        Academic Course regardless of what is rendered, so this is presentation,
        not the control.
      */}
      {selectedCourse ? (
        <div className="min-w-0 space-y-5">
            <Breadcrumbs
              locale={locale}
              label={t.nav.breadcrumb}
              className="mb-2.5"
              items={[
                { label: v3.crumbInstructor, href: `/${locale}/instructor` },
                { label: v3.coursesTitle, href: `/${locale}/instructor/courses` },
                { label: courseTitle(selectedCourse) },
              ]}
            />
            <div
              className="mb-3.5 flex flex-wrap items-center justify-between gap-3"
              data-testid="selected-course-context"
              data-course-id={selectedCourse.id}
              data-revision-id={revision?.id ?? ""}
            >
              <div className="flex min-w-0 flex-col gap-1.5">
                {/* The Course's standing, where the prototype shows it: the state, then the revision. */}
                <div
                  className="flex flex-wrap items-center gap-2"
                  data-testid="course-standing"
                  data-course-stage={standing.stage}
                  data-revision-state={standing.wire}
                  data-editable={standing.editable ? "true" : "false"}
                >
                  <V3Badge tone={headerBadge.tone} data-testid="revision-state">
                    {headerBadge.label}
                  </V3Badge>
                  <span className="text-[0.85rem] text-muted-foreground">{revisionInfo}</span>
                  {/* Who acts next, for a screen reader; the badge and the revision line say it
                      visually. */}
                  <span className="sr-only" data-testid="course-standing-actor">
                    {instructor.standing.actor[standing.actor]}
                  </span>
                </div>
                <h1 className="min-w-0 text-balance font-display text-[1.6rem] font-bold leading-tight text-foreground">
                  <bdi>{courseTitle(selectedCourse)}</bdi>
                </h1>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Popover>
                  <PopoverTrigger asChild>
                    <Button type="button" variant="outline" data-testid="builder-more">
                      <MoreHorizontal className="size-[18px]" aria-hidden />
                      {v3.more}
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent align="end" className="flex w-56 flex-col gap-1 p-1.5">
                    <Link
                      href={`/${locale}/instructor/courses/${encodeURIComponent(selectedCourse.id)}/analytics`}
                      className="rounded-md px-3 py-2 text-sm font-semibold hover:bg-muted"
                    >
                      {instructor.dashboard.analytics}
                    </Link>
                    <Link
                      href={`/${locale}/instructor/courses/${encodeURIComponent(selectedCourse.id)}/announcements`}
                      className="rounded-md px-3 py-2 text-sm font-semibold hover:bg-muted"
                    >
                      {instructor.dashboard.announcements}
                    </Link>
                    <button
                      type="button"
                      onClick={() => setShowRoster((current) => !current)}
                      aria-expanded={showRoster}
                      data-testid="course-roster-toggle"
                      className="rounded-md px-3 py-2 text-start text-sm font-semibold hover:bg-muted"
                    >
                      {showRoster ? t.instructor.roster.close : t.instructor.roster.open}
                    </button>
                  </PopoverContent>
                </Popover>
                {/* Version history lives in the header, reachable from every step (prototype screen 19).
                    Restoring writes the draft, so it is offered only while there is one to write. */}
                {editableWorkflow && selectedCourse.live_revision_id ? (
                  <VersionHistoryPanel
                    courseID={selectedCourse.id}
                    locale={locale}
                    labels={instructor.curriculum}
                    courseTitle={courseDisplayTitle(selectedCourse, locale, instructor.courses.untitled)}
                    onRestored={refreshSelectedCourse}
                  />
                ) : null}
                {selectedCourse.live_revision_id ? (
                  <Button asChild variant="outline">
                    <Link href={`/${locale}/catalog/${encodeURIComponent(selectedCourse.id)}`} data-testid="builder-view-in-store">
                      <Eye className="size-[18px]" aria-hidden />
                      {v3.viewInStore}
                    </Link>
                  </Button>
                ) : null}
                {editableWorkflow ? (
                  <Button
                    type="button"
                    onClick={() => setStepJump((current) => ({ step: "REVIEW", token: current.token + 1 }))}
                    data-testid="builder-publish-now"
                  >
                    <Rocket className="size-[18px]" aria-hidden />
                    {v3.publishNow}
                  </Button>
                ) : null}
              </div>
            </div>

            {editableWorkflow ? null : (
              <p className="text-[0.85rem] text-muted-foreground" data-testid="course-standing-meaning">
                {instructor.standing[standing.stage].meaning}
              </p>
            )}

            <ChangeRequestNotice revision={revision} labels={t.instructor.changeRequest} />


            {showRoster ? <CourseRoster courseID={selectedCourse.id} /> : null}

            {/*
              The academic identity and the price belong to the course whatever state it is in, so
              a revision that is with an administrator still shows both. While the revision *is*
              editable they live inside the authoring workflow's own section, which is where the
              controls that change them belong; rendering them here as well would put the same two
              panels on the screen twice.
            */}
            {!editableWorkflow && (
              <>
                {isAcademicCourse(selectedCourse) && (
                  <AcademicCourseContextPanel
                    course={selectedCourse}
                    labels={instructor.academic}
                    busy={busy}
                    onChangeSubject={handleChangeSubject}
                    onCustomizeAudience={handleCustomizeAudience}
                    onResetAudience={handleResetAudience}
                    onRequestSubject={handleRequestSubject}
                  />
                )}
                <CoursePricingEditor
                  course={selectedCourse}
                  labels={instructor.price}
                  busy={busy}
                  onSave={handleSavePrice}
                  onToggleListing={handleSectionListing}
                />
              </>
            )}

            {/* Edits to a candidate behind a live revision reach nobody until an Admin approves. */}
            {editingPublished ? <EditingPublishedNotice labels={t.instructor.revision} /> : null}

            {/*
              Gated on whether the revision *can* be edited, not on whether one exists. A submitted
              revision still exists, so this used to render the whole authoring form — every input
              live, Submit underneath — for a revision the server refuses every write to.
            */}
            {editableWorkflow && revision?.id && plan ? (
              <AuthoringWorkflow
                plan={plan}
                labels={authoring}
                curriculumLabels={instructor.curriculum}
                courseID={selectedCourse.id}
                jump={stepJump}
                footNote={
                  <span data-testid="course-standing-meaning">{instructor.standing[standing.stage].meaning}</span>
                }
                stepLabels={v3}
              >
                {{
                  BASICS: (
                    <form
                      onSubmit={handleSaveRevision}
                      className="space-y-4 rounded-lg border border-border bg-card p-5 shadow-sm"
                      data-testid="revision-form"
                      aria-label={authoring.section.BASICS.title}
                    >
                      {/*
                        Visible labels, not `aria-label`. These four fields were named only to a
                        screen reader; a sighted Instructor met two identical empty boxes and had to
                        guess which was Arabic from the caret direction.
                      */}
                      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                        <Field label={details.titleAr} htmlFor="revision-title-ar">
                          <Input
                            id="revision-title-ar"
                            type="text"
                            lang="ar"
                            dir="rtl"
                            value={detailTitleAr}
                            onChange={(event) => setDetailTitleAr(event.target.value)}
                            data-testid="revision-title-ar"
                          />
                        </Field>
                        <Field label={details.titleEn} htmlFor="revision-title-en">
                          <Input
                            id="revision-title-en"
                            type="text"
                            lang="en"
                            dir="ltr"
                            value={detailTitleEn}
                            onChange={(event) => setDetailTitleEn(event.target.value)}
                            data-testid="revision-title-en"
                          />
                        </Field>
                        <Field label={details.descriptionAr} htmlFor="revision-description-ar">
                          <Textarea
                            id="revision-description-ar"
                            lang="ar"
                            dir="rtl"
                            rows={3}
                            value={detailDescAr}
                            onChange={(event) => setDetailDescAr(event.target.value)}
                            data-testid="revision-description-ar"
                          />
                        </Field>
                        <Field label={details.descriptionEn} htmlFor="revision-description-en">
                          <Textarea
                            id="revision-description-en"
                            lang="en"
                            dir="ltr"
                            rows={3}
                            value={detailDescEn}
                            onChange={(event) => setDetailDescEn(event.target.value)}
                            data-testid="revision-description-en"
                          />
                        </Field>
                      </div>
                      {/*
                        Legacy study year (D-093 §6). This is part of the legacy classification,
                        which an Academic Course does not carry and must never be asked for — the
                        server refuses it there. It stays available for existing legacy Courses
                        until T5.
                      */}
                      {!isAcademicCourse(selectedCourse) && (
                        <Field
                          label={details.studyYear}
                          htmlFor="revision-study-year"
                          className="max-w-xs"
                        >
                          <Select
                            id="revision-study-year"
                            value={detailStudyYear}
                            onChange={(event) => setDetailStudyYear(event.target.value)}
                            data-testid="revision-study-year"
                          >
                            <option value="">{details.studyYearUnset}</option>
                            {STUDY_YEARS.map((year) => (
                              <option key={year} value={year}>
                                {details.studyYears[year]}
                              </option>
                            ))}
                          </Select>
                        </Field>
                      )}
                      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
                        <Button
                          type="submit"
                          size="sm"
                          disabled={busy}
                          data-testid="save-revision"
                        >
                          {busy ? details.saving : authoring.saveAndContinue}
                        </Button>
                        <AuthoringSaveStateLine state={saveState} labels={authoring} />
                      </div>
                      <AuthoringAdvanceOn section="BASICS" token={basicsAdvanceToken} />
                    </form>
                  ),
                  DETAILS: (
                    <div className="space-y-5">
                      {isAcademicCourse(selectedCourse) && (
                        <AcademicCourseContextPanel
                          course={selectedCourse}
                          labels={instructor.academic}
                          busy={busy}
                          onChangeSubject={handleChangeSubject}
                          onCustomizeAudience={handleCustomizeAudience}
                          onResetAudience={handleResetAudience}
                          onRequestSubject={handleRequestSubject}
                        />
                      )}
                      <AuthoringContinue section="DETAILS" label={authoring.continueAction} />
                    </div>
                  ),
                  PRICING: (
                    <div className="space-y-5">
                      {/* The Instructor's own prices (D-119 item 3), a step of their own. */}
                      <CoursePricingEditor
                        course={selectedCourse}
                        labels={instructor.price}
                        busy={busy}
                        onSave={handleSavePrice}
                        onToggleListing={handleSectionListing}
                      />
                      <AuthoringContinue section="PRICING" label={authoring.continueAction} />
                    </div>
                  ),
                  PREVIEW: (
                    <div className="space-y-5">
                      {/* The V3 prototype's two cards side by side (screen 06): the cover, and the
                          lessons visitors may watch free. */}
                      <div className="grid items-start gap-4 lg:grid-cols-2">
                      <CourseThumbnailUpload
                        key={revision.id}
                        courseID={selectedCourse.id}
                        revisionID={revision.id}
                        assetID={revision.thumbnail_asset_version_id}
                        disabled={busy}
                        unresolved={Boolean(thumbnailBlocked[revision.id])}
                        onChanged={refreshSelectedCourse}
                        title={courseDisplayTitle(selectedCourse, locale, instructor.courses.untitled)}
                        code={selectedCourse.academic_context?.subject?.official_code}
                        onBlockedChange={(blocked) =>
                          setThumbnailBlocked((current) => ({ ...current, [revision.id!]: blocked }))
                        }
                      />
                      {/* Public preview is a LESSON permission now, so this section teaches that
                          workflow first and the separate course-level upload is no longer the
                          normal way to create a preview.

                          The old uploader is not deleted, and neither is any preview it produced —
                          a revision that already points at one keeps managing it below, clearly
                          labelled as the legacy surface. But a revision with no legacy preview is
                          never offered it: showing both as peers would teach the architecture the
                          product is moving away from, and every new preview created through it
                          would be more legacy data to carry. */}
                      <LessonPreviewGuidance copy={instructor.media.preview}>
                        <FreePreviewLessons
                          courseID={selectedCourse.id}
                          revisionID={revision.id}
                          sections={revision.sections ?? []}
                          locale={locale}
                          labels={instructor.curriculum}
                          emptyLabel={instructor.media.preview.lessonFirstEmpty}
                          onChanged={refreshSelectedCourse}
                        />
                      </LessonPreviewGuidance>
                      </div>
                      {revision.preview_asset_version_id ? (
                        // Already has one: it stays a first-class management
                        // surface, because an Instructor who needs to replace or
                        // remove it should not have to go looking.
                        <PublicPreviewUpload
                          courseID={selectedCourse.id}
                          revisionID={revision.id}
                          hasPreview
                          legacy
                          previewAssetVersionID={revision.preview_asset_version_id}
                          previewAssetState={revision.preview_asset_state}
                          locale={locale}
                          onChanged={refreshSelectedCourse}
                        />
                      ) : (
                        // Does not have one: still reachable, but closed and
                        // named as compatibility, so it is never what an
                        // Instructor lands on when creating a preview.
                        <details
                          data-testid="legacy-preview-disclosure"
                          className="rounded-lg border border-dashed border-border p-3"
                        >
                          <summary className="cursor-pointer text-sm font-semibold text-muted-foreground focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary">
                            {instructor.media.preview.legacyDisclosure}
                          </summary>
                          <div className="mt-3">
                            <PublicPreviewUpload
                              courseID={selectedCourse.id}
                              revisionID={revision.id}
                              hasPreview={false}
                              legacy
                              previewAssetVersionID={revision.preview_asset_version_id}
                              previewAssetState={revision.preview_asset_state}
                              locale={locale}
                              onChanged={refreshSelectedCourse}
                            />
                          </div>
                        </details>
                      )}
                      <AuthoringContinue section="PREVIEW" label={authoring.continueAction} />
                    </div>
                  ),
                  CURRICULUM: (
                    <div className="space-y-5">
                      <CurriculumBuilder
                        revision={revision}
                        courseID={selectedCourse.id}
                        busy={busy || orderState === "SAVING"}
                        orderState={orderState}
                        orderError={orderError}
                        labels={instructor.curriculum}
                        explorer={v3}
                        onOpenPricing={() => setStepJump((current) => ({ step: "PRICING", token: current.token + 1 }))}
                        lessonDrafts={lessonDrafts}
                        sectionTitleAr={secTitleAr}
                        sectionTitleEn={secTitleEn}
                        onSectionTitleChange={(patch) => {
                          if (patch.ar !== undefined) setSecTitleAr(patch.ar);
                          if (patch.en !== undefined) setSecTitleEn(patch.en);
                        }}
                        onLessonDraftChange={(sectionID, draft) =>
                          setLessonDrafts((current) => ({ ...current, [sectionID]: draft }))
                        }
                        onAddSection={handleAddSection}
                        onAddLesson={handleAddLesson}
                        onDeleteSection={handleDeleteSection}
                        onDeleteLesson={handleDeleteLesson}
                        onReorderSections={handleReorderSections}
                        onReorderLessons={handleReorderLessons}
                        onContentChanged={refreshSelectedCourse}
                      />
                      <AuthoringContinue section="CURRICULUM" label={authoring.continueAction} />
                    </div>
                  ),
                  REVIEW: (
                    <div className="space-y-5">
                    <SubmissionPanel
                      course={selectedCourse}
                      labels={instructor.submission}
                      mode={publication}
                      busy={busy || Boolean(thumbnailBlocked[revision.id])}
                      rejection={submitRejection}
                      onSubmit={handleSubmit}
                      onFix={(step) => setStepJump((current) => ({ step, token: current.token + 1 }))}
                      notice={
                        mediaGuidance(plan) === "PROCESSING" ? (
                          <Alert tone="info" title={instructor.builderGuidance.mediaProcessing} />
                        ) : mediaGuidance(plan) === "ATTENTION" ? (
                          <Alert tone="error" title={instructor.builderGuidance.mediaAttention} />
                        ) : null
                      }
                    />
                    </div>
                  ),
                }}
              </AuthoringWorkflow>
            ) : standing.stage === "IN_REVIEW" && revision ? (
              <SubmittedCourseSummary revision={revision} labels={instructor.submitted} />
            ) : (
              <RevisionWorkflowPanel
                workflow={workflow}
                busy={busy}
                labels={t.instructor.revision}
                onStart={handleStartRevision}
              />
            )}
        </div>
      ) : loading ? (
        // Until the list has loaded, the Course is not known to be missing.
        <div data-testid="course-workspace-loading" aria-hidden="true" />
      ) : (
        <EmptyState title={instructor.courses.notFoundTitle} description={instructor.courses.notFoundBody} />
      )}
    </WorkspacePage>
  );
}
