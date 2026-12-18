"use client";

import React, { useEffect, useState } from "react";
import { getAuthoringSubject, type AuthoringSubject } from "@/lib/api/authoring-academic";
import { AcademicSubjectPicker, type AcademicSubjectSelection } from "./academic-subject-picker";
import { useLocale } from "@/lib/i18n/locale-provider";
import type { CourseWire } from "@/lib/api/authoring";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { Button } from "@/components/ui/button";
import { RevisionAudienceEditor } from "./revision-audience-editor";
import { SubjectRequestState, type MissingSubjectInput } from "./subject-request-state";
import { academicIdentity } from "./academic-identity";

/**
 * The academic identity of an Academic Catalog Course, on the authoring surface
 * (D-093 §4, §5).
 *
 * Subject is Course-level stable identity, not revision metadata: a Course that
 * teaches a different Subject is a different Course. So this panel shows the
 * Subject as identity and offers to change it only while the lifecycle genuinely
 * permits — never as a disabled legacy selector.
 *
 * The three states, all decided from server facts:
 *
 *   never published, not under review  → correctable
 *   candidate under review             → read-only, explained
 *   published                          → read-only academic identity, permanent
 *
 * The server enforces all three independently (T4-A domain command plus a
 * database trigger). Nothing here is the control; it only avoids offering an
 * action that would be refused.
 *
 * The identity itself is read from the Course payload, which has carried the expanded academic
 * context — university, subject, code, owning units, both languages — all along. This panel used
 * to render "Loading Subject details…" while re-fetching a Subject it had already been handed, so
 * the Instructor's own university appeared a request later than the Course it belongs to. The
 * fetch remains, because the audience editor needs the Subject's Programme associations and those
 * are not on the Course payload; it no longer gates the identity.
 */
export function AcademicCourseContextPanel({
  course,
  labels,
  onChangeSubject,
  onCustomizeAudience,
  onResetAudience,
  onRequestSubject,
  busy = false,
}: {
  course: CourseWire;
  labels: Dictionary["instructor"]["academic"];
  onChangeSubject: (subjectID: string) => void;
  onCustomizeAudience: (programIDs: string[]) => void;
  onResetAudience: () => void;
  onRequestSubject: (input: MissingSubjectInput) => Promise<boolean>;
  busy?: boolean;
}) {
  const { locale } = useLocale();
  const [subject, setSubject] = useState<AuthoringSubject | null>(null);
  const [editing, setEditing] = useState(false);

  const institutionID = course.institution_id ?? "";
  const subjectID = course.subject_id ?? "";
  const identity = academicIdentity(course, locale);

  // `live_revision_id` is the publication-history fact the whole product uses;
  // it is set once and never cleared.
  const published = Boolean(course.live_revision_id);
  const underReview = course.editable_revision?.state === "PENDING_REVIEW";
  const correctable = !published && !underReview;
  const activeRevision = course.editable_revision ?? course.live_revision;
  const audienceEditable =
    activeRevision?.state === "DRAFT" || activeRevision?.state === "CHANGES_REQUESTED";

  useEffect(() => {
    if (!institutionID || !subjectID) {
      setSubject(null);
      return;
    }
    getAuthoringSubject({ institutionID, subjectID, locale })
      .then(setSubject)
      .catch(() => setSubject(null));
  }, [institutionID, subjectID, locale]);

  const apply = (selection: AcademicSubjectSelection | null) => {
    if (!selection) return;
    onChangeSubject(selection.subject.id);
    setEditing(false);
  };

  return (
    <section
      data-testid="academic-course-context"
      aria-labelledby="academic-identity-title"
      className="space-y-4"
    >
      {/* The step's own heading names the step; this names the identity for assistive technology. */}
      <h3 id="academic-identity-title" className="sr-only">
        {labels.title}
      </h3>
      <p className="sr-only">{labels.lead}</p>

      {/* The V3 prototype's two picker cards (D-119 item 13): 1. the university, 2. the subject. */}
      <div className="grid gap-4 md:grid-cols-2">
        <PickerCard title={labels.universityStep} testID="academic-course-university-card">
          {identity ? (
            <ChoiceRow selected label={identity.institution} />
          ) : (
            <p className="text-sm text-muted-foreground">{labels.loading}</p>
          )}
          {/* A Course does not migrate between universities; the server refuses it. */}
          <p className="mt-3 text-xs text-muted-foreground">{labels.universityFixed}</p>
        </PickerCard>

        <PickerCard
          title={labels.subjectStep}
          testID="academic-course-subject-card"
          action={
            correctable && !editing ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setEditing(true)}
                disabled={busy}
                data-testid="academic-course-edit-subject"
              >
                {labels.change}
              </Button>
            ) : null
          }
        >
          {correctable && editing ? (
            <div className="space-y-3" data-testid="academic-course-subject-editor">
              {/*
                Scoped to the Course's own Institution. A Course's University is
                stable academic context after creation: the Subject may be corrected
                within it, but a Course does not migrate between universities, and a
                Subject from another Institution is refused by the server and by a
                composite foreign key.
              */}
              <AcademicSubjectPicker
                idPrefix="academic-course"
                initialInstitutionID={institutionID}
                onChange={apply}
                disabled={busy}
              />
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setEditing(false)}
                data-testid="academic-course-cancel-subject"
              >
                {labels.cancel}
              </Button>
            </div>
          ) : identity && (identity.subject || subjectID) ? (
            /*
             * Named terms rather than unlabelled lines. The Instructor is being asked to confirm that
             * this is the right course for the right subject at the right university, and a stack of
             * bare strings does not say which of them is which.
             */
            <div data-testid="academic-course-subject">
              <ChoiceRow
                selected
                // A linked Subject whose name has not come back still shows its code rather than an
                // endless "Loading".
                label={identity.subject || identity.subjectCode || "—"}
                code={identity.subject ? identity.subjectCode : undefined}
                testID="academic-course-subject-name"
              />
              {/* The university is in its own card and the code beside the title; the owning units
                  are the one term left to name. */}
              {identity.units.length > 0 ? (
                <dl className="mt-3">
                  <AcademicTerm
                    label={labels.unitLabel}
                    value={identity.units.join(" · ")}
                    testID="academic-course-subject-context"
                  />
                </dl>
              ) : null}
            </div>
          ) : subjectID ? (
            <p className="text-sm text-muted-foreground">{labels.loading}</p>
          ) : (
            <SubjectRequestState courseID={course.id} busy={busy} onRequest={onRequestSubject} />
          )}

          {published && (
            <p className="mt-3 text-xs text-muted-foreground" data-testid="academic-course-subject-locked">
              {labels.lockedPublished}
            </p>
          )}
          {!published && underReview && (
            <p className="mt-3 text-xs text-muted-foreground" data-testid="academic-course-subject-in-review">
              {labels.lockedInReview}
            </p>
          )}
        </PickerCard>
      </div>

      {subjectID && subject ? (
        <PickerCard title={labels.audienceTitle} testID="academic-course-audience-card">
          <RevisionAudienceEditor
            subject={subject}
            audience={activeRevision?.audience}
            labels={labels.audience}
            editable={audienceEditable}
            busy={busy}
            onCustomize={onCustomizeAudience}
            onReset={onResetAudience}
          />
        </PickerCard>
      ) : null}
    </section>
  );
}

/** One of the prototype's picker cards: a numbered heading, an optional action, a body. */
function PickerCard({
  title,
  action,
  testID,
  children,
}: {
  title: string;
  action?: React.ReactNode;
  testID?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="rounded-lg border border-border bg-card shadow-sm" data-testid={testID}>
      <div className="flex min-h-[60px] items-center justify-between gap-3 border-b border-border px-[18px] py-3">
        <h4 className="font-display text-[1.05rem] font-bold text-foreground">{title}</h4>
        {action}
      </div>
      <div className="p-[18px]">{children}</div>
    </div>
  );
}

/** A chosen option, drawn as the prototype's selected radio row. It reports; it is not a control. */
function ChoiceRow({
  selected,
  label,
  code,
  testID,
}: {
  selected: boolean;
  label: string;
  code?: string | null;
  testID?: string;
}) {
  return (
    <div
      className={
        selected
          ? "flex min-h-[48px] items-center gap-3 rounded-md border border-primary bg-gx-blue-50 px-3.5 py-2.5 shadow-[inset_0_0_0_1px_hsl(var(--primary))] dark:bg-primary/15"
          : "flex min-h-[48px] items-center gap-3 rounded-md border border-border px-3.5 py-2.5"
      }
    >
      <span
        aria-hidden
        className="grid size-[18px] shrink-0 place-items-center rounded-full border-2 border-primary"
      >
        {selected ? <span className="size-2 rounded-full bg-primary" /> : null}
      </span>
      <span className="flex min-w-0 flex-wrap items-baseline gap-x-2 font-semibold text-foreground" data-testid={testID}>
        <bdi>{label}</bdi>
        {code ? (
          <span dir="ltr" className="font-mono text-[0.82rem] font-normal text-muted-foreground [unicode-bidi:isolate]">
            {code}
          </span>
        ) : null}
      </span>
    </div>
  );
}

function AcademicTerm({
  label,
  value,
  testID,
}: {
  label: string;
  value: string;
  testID?: string;
}) {
  return (
    <div>
      <dt className="font-display text-xs font-bold uppercase tracking-wide text-muted-foreground">
        {label}
      </dt>
      {/* Arabic institution names sit beside Latin course codes in the same list. */}
      <dd className="mt-0.5 text-sm text-foreground" data-testid={testID}>
        <bdi>{value}</bdi>
      </dd>
    </div>
  );
}
