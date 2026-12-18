"use client";

import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from "react";
import {
  addAdminActivityNote,
  auditActionLabel,
  auditModuleLabel,
  listAdminActivityNotes,
  listAdminAuditEvents,
  setAdminActivityReview,
  type AdminActivityReview,
  type AdminActivityReviewNote,
  type AdminActivityReviewState,
  type AdminAuditEvent,
  type AdminAuditFilters,
  type AdminAuditPage,
} from "@/lib/api/admin-operations";
import { currentCSRFToken } from "@/lib/identity/session";
import { describeApiError } from "@/lib/api/api-error";
import { formatDateTime } from "@/lib/i18n/format";
import { useLocale } from "@/lib/i18n/locale-provider";
import { ErrorState } from "@/components/common/error-state";
import { EmptyState } from "@/components/common/empty-state";
import { LoadingState } from "@/components/common/loading-state";
import { StatusBadge } from "@/components/common/status-badge";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { cn } from "@/lib/utils";
import { SERVER_WRITTEN_REASONS } from "./audit-server-reasons";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableContainer,
  TableHead,
  TableHeaderCell,
  TableRow,
} from "@/components/ui/table";
import {
  WorkspacePage,
  WorkspacePageHeader,
  WorkspaceToolbar,
} from "@/components/layout/workspace-page";
import { auditChanges, localizedTitle } from "./audit-changes";

type AuditDraft = {
  reviewState: string;
  actor: string;
  action: string;
  module: string;
  targetType: string;
  from: string;
  to: string;
};

const EMPTY_DRAFT: AuditDraft = {
  reviewState: "",
  actor: "",
  action: "",
  module: "",
  targetType: "",
  from: "",
  to: "",
};

const PAGE_LIMIT = 20;
const UUID_LIKE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi;

export function AdminAudit() {
  const { locale, t } = useLocale();
  const copy = t.adminAudit;
  const [draft, setDraft] = useState<AuditDraft>(EMPTY_DRAFT);
  const [filters, setFilters] = useState<AdminAuditFilters>({ page: 1, limit: PAGE_LIMIT });
  // The Course the list is narrowed to, with the title it was chosen by (the API takes the ID).
  const [course, setCourse] = useState<{ id: string; title: string } | null>(null);
  const [result, setResult] = useState<AdminAuditPage | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "failed">("loading");
  const [error, setError] = useState<string | null>(null);
  const requestSequence = useRef(0);

  const loadEvents = useCallback(async () => {
    const requestID = ++requestSequence.current;
    setState("loading");
    setError(null);
    try {
      const next = await listAdminAuditEvents(locale, filters);
      if (requestID !== requestSequence.current) return;
      setResult(next);
      setState("ready");
    } catch (cause) {
      if (requestID !== requestSequence.current) return;
      setError(describeApiError(cause, locale));
      setState("failed");
    }
  }, [filters, locale]);

  useEffect(() => {
    void loadEvents();
  }, [loadEvents]);

  const updateDraft = <K extends keyof AuditDraft>(key: K, value: AuditDraft[K]) => {
    setDraft((current) => ({ ...current, [key]: value }));
  };

  const applyFilters = (event: FormEvent) => {
    event.preventDefault();
    setFilters({
      reviewState: draft.reviewState,
      actor: draft.actor,
      action: draft.action,
      module: draft.module,
      targetType: draft.targetType,
      from: draft.from,
      to: draft.to,
      courseId: course?.id,
      page: 1,
      limit: PAGE_LIMIT,
    });
  };

  /** The prototype's review chips (screen 36) narrow the list at once; the other filters wait for Apply. */
  const filterReview = (reviewState: string) => {
    setDraft((current) => ({ ...current, reviewState }));
    setFilters((current) => ({ ...current, reviewState, page: 1, asOf: undefined }));
  };

  const filterCourse = (next: { id: string; title: string } | null) => {
    setCourse(next);
    setFilters((current) => ({ ...current, courseId: next?.id, page: 1, asOf: undefined }));
  };

  /** Installs the server's answer for one event's review without reloading the page. */
  const replaceReview = (eventID: string, review: AdminActivityReview) => {
    setResult((current) =>
      current
        ? { ...current, audit_events: current.audit_events.map((event) => (event.id === eventID ? { ...event, review } : event)) }
        : current,
    );
  };

  const clearFilters = () => {
    setDraft(EMPTY_DRAFT);
    setCourse(null);
    setFilters({ page: 1, limit: PAGE_LIMIT });
  };

  return (
    <WorkspacePage testID="admin-audit-page">
      <WorkspacePageHeader
        title={copy.title}
        description={copy.description}
        status={
          result ? (
            <span className="text-sm font-semibold text-muted-foreground" aria-live="polite">
              {result.audit_events.length} {copy.resultCount}
            </span>
          ) : null
        }
      />
      <WorkspaceToolbar>
        <form onSubmit={applyFilters} className="w-full rounded-lg border border-border bg-card p-4 shadow-sm">
          <div role="group" aria-label={copy.review.filterLabel} className="mb-3.5 flex flex-wrap gap-1.5" data-testid="admin-audit-review-filter">
            {(["", "NEEDS_ATTENTION", "REVIEWED", "INTERVENED", "NONE"] as const).map((value) => {
              const pressed = (filters.reviewState ?? "") === value;
              return (
                <button
                  key={value || "ALL"}
                  type="button"
                  aria-pressed={pressed}
                  onClick={() => filterReview(value)}
                  data-testid={`admin-audit-review-${value || "ALL"}`}
                  className={cn(
                    "rounded-full border px-3 py-1 text-[0.8rem] font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    pressed
                      ? "border-gx-navy bg-gx-navy text-white"
                      : "border-border bg-card text-gx-ink-700 hover:bg-muted dark:text-muted-foreground",
                  )}
                >
                  {value ? copy.review.states[value] : copy.review.all}
                </button>
              );
            })}
          </div>
          {/* On a phone: search and action full width, module and target side by side, the two
              dates side by side — the list starts a screen sooner than with one field per line. */}
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <Field label={copy.actorLabel} htmlFor="admin-audit-actor" className="max-sm:col-span-2">
            <Input
              id="admin-audit-actor"
              value={draft.actor}
              onChange={(event) => updateDraft("actor", event.target.value)}
              placeholder={copy.actorPlaceholder}
              autoComplete="off"
            />
          </Field>
          <Field label={copy.actionLabel} htmlFor="admin-audit-action" className="max-sm:col-span-2">
            <Select
              id="admin-audit-action"
              value={draft.action}
              onChange={(event) => updateDraft("action", event.target.value)}
            >
              <option value="">{copy.allActions}</option>
              {Object.entries(copy.actions).map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </Select>
          </Field>
          <Field label={copy.moduleLabel} htmlFor="admin-audit-module">
            <Select
              id="admin-audit-module"
              value={draft.module}
              onChange={(event) => updateDraft("module", event.target.value)}
            >
              <option value="">{copy.allModules}</option>
              {Object.entries(copy.modules).map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </Select>
          </Field>
          <Field label={copy.targetLabel} htmlFor="admin-audit-target">
            <Select
              id="admin-audit-target"
              value={draft.targetType}
              onChange={(event) => updateDraft("targetType", event.target.value)}
            >
              <option value="">{copy.allTargets}</option>
              {Object.entries(copy.targets).map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </Select>
          </Field>
          </div>
          <div className="mt-3 grid grid-cols-2 items-end gap-3 sm:grid-cols-[repeat(2,minmax(0,12rem))_1fr]">
            <Field label={copy.from} htmlFor="admin-audit-from">
              <Input
                id="admin-audit-from"
                type="date"
                value={draft.from}
                onChange={(event) => updateDraft("from", event.target.value)}
              />
            </Field>
            <Field label={copy.to} htmlFor="admin-audit-to">
              <Input
                id="admin-audit-to"
                type="date"
                value={draft.to}
                onChange={(event) => updateDraft("to", event.target.value)}
              />
            </Field>
            <div className="col-span-2 flex flex-wrap items-end gap-2 sm:col-span-1 sm:justify-end">
              <Button type="submit">{copy.applyFilters}</Button>
              <Button type="button" variant="outline" onClick={clearFilters}>
                {copy.clearFilters}
              </Button>
            </div>
          </div>
        </form>
      </WorkspaceToolbar>

      {course ? (
        <div className="mt-4 flex flex-wrap items-center gap-2" data-testid="admin-audit-course-filter">
          <span className="rounded-pill bg-primary/10 px-3 py-1 text-sm font-semibold text-primary">
            {copy.courseFilter.replace("{course}", course.title)}
          </span>
          <Button type="button" variant="outline" size="sm" onClick={() => filterCourse(null)}>
            {copy.clearCourseFilter}
          </Button>
        </div>
      ) : null}

      {state === "failed" ? (
        <ErrorState
          className="mt-6"
          title={copy.loadFailed}
          detail={error}
          retryLabel={copy.retry}
          onRetry={() => setFilters((current) => ({ ...current }))}
          testID="admin-audit-error"
        />
      ) : null}
      {state === "loading" ? (
        <LoadingState className="mt-6" label={copy.loading} testID="admin-audit-loading" />
      ) : null}
      {state === "ready" && result && result.audit_events.length === 0 ? (
        <div className="mt-6">
          <EmptyState density="compact" headingLevel={2} title={copy.empty} description={copy.emptyDescription} />
        </div>
      ) : null}
      {state === "ready" && result && result.audit_events.length > 0 ? (
        <>
          <div className="mt-6 hidden md:block">
            <AuditTable events={result.audit_events} locale={locale} copy={copy} onReviewed={replaceReview} onCourse={filterCourse} />
          </div>
          <ul className="mt-6 space-y-3 md:hidden" aria-label={copy.title}>
            {result.audit_events.map((event) => (
              <li key={event.id}>
                <AuditCard event={event} locale={locale} copy={copy} onReviewed={replaceReview} onCourse={filterCourse} />
              </li>
            ))}
          </ul>
          <AuditPagination
            page={result.page}
            hasMore={result.has_more}
            onPageChange={(page) => setFilters((current) => ({
              ...current,
              page,
              asOf: page === 1 ? undefined : result.as_of,
            }))}
            copy={copy}
          />
        </>
      ) : null}
    </WorkspacePage>
  );
}

type AuditCopy = ReturnType<typeof useLocale>["t"]["adminAudit"];
type ReviewHandler = (eventID: string, review: AdminActivityReview) => void;
type CourseHandler = (course: { id: string; title: string }) => void;

function AuditTable({
  events,
  locale,
  copy,
  onReviewed,
  onCourse,
}: {
  events: AdminAuditEvent[];
  locale: "ar" | "en";
  copy: AuditCopy;
  onReviewed: ReviewHandler;
  onCourse: CourseHandler;
}) {
  return (
    <TableContainer>
      <Table>
        <TableCaption>{copy.tableCaption}</TableCaption>
        <TableHead>
          <TableRow>
            {/* The prototype's five questions (screen 36): when, who, what, where, and its review. */}
            <TableHeaderCell scope="col">{copy.occurredAt}</TableHeaderCell>
            <TableHeaderCell scope="col">{copy.actorLabel}</TableHeaderCell>
            <TableHeaderCell scope="col">{copy.whatColumn}</TableHeaderCell>
            <TableHeaderCell scope="col">{copy.courseColumn}</TableHeaderCell>
            <TableHeaderCell scope="col">{copy.review.column}</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {events.map((event) => (
            <TableRow key={event.id}>
              <TableCell className="whitespace-nowrap align-top text-sm">
                <time dateTime={event.occurred_at}>{formatDateTime(event.occurred_at, locale)}</time>
              </TableCell>
              <TableCell className="align-top"><AuditActor event={event} copy={copy} /></TableCell>
              <TableCell className="min-w-64 max-w-md align-top">
                <AuditAction event={event} copy={copy} />
                <div className="mt-1 text-sm"><AuditTarget event={event} locale={locale} copy={copy} /></div>
                <p className="mt-1 text-xs text-muted-foreground">{auditReasonLabel(event, copy)}</p>
                <AuditChanges event={event} locale={locale} copy={copy} />
              </TableCell>
              <TableCell className="align-top"><AuditCourse event={event} locale={locale} copy={copy} onCourse={onCourse} /></TableCell>
              <TableCell className="min-w-48 align-top"><AuditReview event={event} locale={locale} copy={copy} onReviewed={onReviewed} /></TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  );
}

function AuditCard({
  event,
  locale,
  copy,
  onReviewed,
  onCourse,
}: {
  event: AdminAuditEvent;
  locale: "ar" | "en";
  copy: AuditCopy;
  onReviewed: ReviewHandler;
  onCourse: CourseHandler;
}) {
  return (
    <article className="rounded-lg border border-border bg-card p-4 shadow-sm">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <AuditAction event={event} copy={copy} />
        <time className="text-xs text-muted-foreground" dateTime={event.occurred_at}>
          {formatDateTime(event.occurred_at, locale)}
        </time>
      </div>
      <dl className="mt-4 grid gap-2 text-sm">
        <div className="flex flex-wrap gap-2">
          <dt className="text-muted-foreground">{copy.actorLabel}:</dt>
          <dd><AuditActor event={event} copy={copy} /></dd>
        </div>
        <div className="flex flex-wrap gap-2">
          <dt className="text-muted-foreground">{copy.targetLabel}:</dt>
          <dd><AuditTarget event={event} locale={locale} copy={copy} /></dd>
        </div>
        <div className="flex flex-wrap gap-2">
          <dt className="text-muted-foreground">{copy.courseColumn}:</dt>
          <dd><AuditCourse event={event} locale={locale} copy={copy} onCourse={onCourse} /></dd>
        </div>
        <div className="flex flex-wrap gap-2">
          <dt className="text-muted-foreground">{copy.reason}:</dt>
          <dd className="text-foreground">
            {auditReasonLabel(event, copy)}
            <AuditChanges event={event} locale={locale} copy={copy} />
          </dd>
        </div>
      </dl>
      <div className="mt-4 border-t border-border pt-3">
        <AuditReview event={event} locale={locale} copy={copy} onReviewed={onReviewed} />
      </div>
    </article>
  );
}

function AuditAction({
  event,
  copy,
}: {
  event: AdminAuditEvent;
  copy: ReturnType<typeof useLocale>["t"]["adminAudit"];
}) {
  return (
    <div>
      <p className="font-display font-bold text-foreground">
        {auditActionLabel(event.action, copy.labels)}
      </p>
      <p className="mt-1 text-xs text-muted-foreground">
        {auditModuleLabel(event.module, copy.labels)}
      </p>
    </div>
  );
}

function AuditActor({
  event,
  copy,
}: {
  event: AdminAuditEvent;
  copy: ReturnType<typeof useLocale>["t"]["adminAudit"];
}) {
  const label = humanLabel(event.actor_display_name, copy.unknownActor);
  const roleLabel = copy.roles[event.actor_role as keyof typeof copy.roles] ?? event.actor_role;
  return (
    <span className="inline-flex items-center gap-2.5">
      <span
        aria-hidden
        className="grid size-8 shrink-0 place-items-center rounded-full bg-gx-blue-50 text-sm font-bold text-primary"
      >
        {Array.from(label.trim())[0] ?? "?"}
      </span>
      <span className="flex min-w-0 flex-col">
        <span className="font-semibold text-foreground">{label}</span>
        <span className="text-xs text-muted-foreground">{roleLabel}</span>
      </span>
    </span>
  );
}

function AuditTarget({
  event,
  locale,
  copy,
}: {
  event: AdminAuditEvent;
  locale: "ar" | "en";
  copy: ReturnType<typeof useLocale>["t"]["adminAudit"];
}) {
  const typeLabel = copy.targets[event.target_type as keyof typeof copy.targets] ?? event.target_type;
  // A Lesson, Section, subject or university is named by its title, with what kind of thing it is
  // (and, for a subject, its code and university) underneath.
  const subject = event.context?.subject;
  const named =
    (event.target_type === "LESSON" && localizedTitle(event.context?.lesson, locale)) ||
    (event.target_type === "SECTION" && localizedTitle(event.context?.sections?.[event.target_id], locale)) ||
    (event.target_type === "ACADEMIC_SUBJECT" && localizedTitle(subject, locale)) ||
    (event.target_type === "ACADEMIC_INSTITUTION" && localizedTitle(event.context?.institution, locale)) ||
    "";
  if (named) {
    const university = event.target_type === "ACADEMIC_SUBJECT" ? localizedTitle(event.context?.institution, locale) : "";
    const detail = [typeLabel, subject?.code && event.target_type === "ACADEMIC_SUBJECT" ? subject.code : "", university]
      .filter(Boolean)
      .join(" · ");
    return (
      <span className="flex flex-col" data-testid="admin-audit-target">
        <span className="font-semibold text-foreground">{named}</span>
        <span className="text-xs text-muted-foreground"><bdi>{detail}</bdi></span>
      </span>
    );
  }
  const targetLabel = humanLabel(event.target_label || typeLabel, copy.unknownTarget);
  return <span className="font-semibold text-foreground">{targetLabel}</span>;
}

/** The Course an event is about, as a control that narrows the list to that Course. */
function AuditCourse({
  event,
  locale,
  copy,
  onCourse,
}: {
  event: AdminAuditEvent;
  locale: "ar" | "en";
  copy: AuditCopy;
  onCourse: CourseHandler;
}) {
  const course = event.context?.course;
  const title = localizedTitle(course, locale);
  if (!course || !title) return <span className="text-sm text-muted-foreground">{copy.noCourse}</span>;
  return (
    <button
      type="button"
      onClick={() => onCourse({ id: course.id, title })}
      aria-label={copy.showCourseActivity.replace("{course}", title)}
      data-testid="admin-audit-course"
      className="rounded-sm text-start font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {title}
    </button>
  );
}

/** Before and after, for the values an Admin reconciles against (see audit-changes). */
function AuditChanges({ event, locale, copy }: { event: AdminAuditEvent; locale: "ar" | "en"; copy: AuditCopy }) {
  const changes = auditChanges(event.metadata, event.context, locale, copy.changes, event.target_type);
  if (changes.length === 0) return null;
  return (
    <dl className="mt-2 space-y-1 text-xs" aria-label={copy.changesLabel} data-testid="admin-audit-changes">
      {changes.map((change) => (
        <div key={change.label} className="flex flex-wrap items-baseline gap-x-1.5">
          <dt className="font-semibold text-muted-foreground">{change.label}:</dt>
          <dd className="text-foreground">
            <span>{change.before}</span>
            <span aria-hidden className="mx-1 text-muted-foreground rtl:rotate-180 inline-block">→</span>
            <span className="sr-only"> {copy.changeTo} </span>
            <span className="font-semibold">{change.after}</span>
          </dd>
        </div>
      ))}
    </dl>
  );
}

function AuditPagination({
  page,
  hasMore,
  onPageChange,
  copy,
}: {
  page: number;
  hasMore: boolean;
  onPageChange: (page: number) => void;
  copy: ReturnType<typeof useLocale>["t"]["adminAudit"];
}) {
  return (
    <nav className="mt-6 flex items-center justify-between gap-3" aria-label={copy.pagination}>
      <Button type="button" variant="outline" size="sm" disabled={page <= 1} onClick={() => onPageChange(page - 1)}>
        {copy.previous}
      </Button>
      <span className="text-sm font-semibold text-muted-foreground">{copy.page} {page}</span>
      <Button type="button" variant="outline" size="sm" disabled={!hasMore} onClick={() => onPageChange(page + 1)}>
        {copy.next}
      </Button>
    </nav>
  );
}

function auditReasonLabel(event: AdminAuditEvent, copy: ReturnType<typeof useLocale>["t"]["adminAudit"]): string {
  const value = event.reason;
  const known = (copy.reasonLabels as Record<string, string>)[value];
  if (known) return known;
  // Only an administrator types a reason. Anyone else's event — and an administrator's event whose
  // reason the server stamped itself — carries an English sentence repeating the action beside it,
  // which is not a reason anybody gave.
  if (event.actor_role !== "ADMIN" || SERVER_WRITTEN_REASONS.has(value)) return copy.recordedAutomatically;
  if (!value.trim()) return copy.reasonUnavailable;
  return copy.operatorReason + ": " + value;
}

function humanLabel(value: string, fallback: string): string {
  if (!value.trim()) return fallback;
  return value.replace(UUID_LIKE, fallback);
}

const REVIEW_TONE: Record<AdminActivityReviewState, "accent" | "neutral" | "default"> = {
  NEEDS_ATTENTION: "accent",
  REVIEWED: "neutral",
  INTERVENED: "default",
};

/**
 * The Admin's review of one event (D-119).
 *
 * Kept visibly apart from the event: the row above is what happened and never changes; this is
 * what an administrator decided about it afterwards. Marking an event reviewed does not undo or
 * edit anything the Instructor did, and nothing here blocks them.
 */
function AuditReview({
  event,
  locale,
  copy,
  onReviewed,
}: {
  event: AdminAuditEvent;
  locale: "ar" | "en";
  copy: AuditCopy;
  onReviewed: ReviewHandler;
}) {
  const review: AdminActivityReview = event.review ?? { explicit: false, revision: 0, note_count: 0 };
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [notesOpen, setNotesOpen] = useState(false);
  const [notes, setNotes] = useState<AdminActivityReviewNote[] | null>(null);
  const [draft, setDraft] = useState("");
  // The table and card layouts are both mounted; ids must not collide between them.
  const notesPanelID = useId();
  const noteInputID = useId();

  const run = async (action: (csrf: string) => Promise<void>) => {
    const csrf = currentCSRFToken();
    if (!csrf) {
      setMessage(copy.review.csrfMissing);
      return;
    }
    setBusy(true);
    setMessage(null);
    try {
      await action(csrf);
    } catch (cause) {
      setMessage(describeApiError(cause, locale));
    } finally {
      setBusy(false);
    }
  };

  const mark = (state: AdminActivityReviewState) =>
    run(async (csrf) => {
      const next = await setAdminActivityReview({
        locale, csrf, eventID: event.id, state, expectedRevision: review.revision,
      });
      onReviewed(event.id, next);
    });

  const openNotes = async () => {
    setNotesOpen((open) => !open);
    if (notes === null) {
      try {
        setNotes(await listAdminActivityNotes(event.id, locale));
      } catch (cause) {
        setMessage(describeApiError(cause, locale));
      }
    }
  };

  const saveNote = (submit: FormEvent) => {
    submit.preventDefault();
    const body = draft.trim();
    if (!body) return;
    void run(async (csrf) => {
      const note = await addAdminActivityNote({ locale, csrf, eventID: event.id, body });
      setNotes((current) => [...(current ?? []), note]);
      setDraft("");
      onReviewed(event.id, { ...review, note_count: review.note_count + 1 });
    });
  };

  return (
    <div className="space-y-2" data-testid="audit-review" data-event-id={event.id}>
      <div className="flex flex-wrap items-center gap-2">
        {review.state ? (
          <StatusBadge tone={REVIEW_TONE[review.state]} size="sm" label={copy.review.states[review.state]} />
        ) : (
          <span className="text-xs text-muted-foreground">{copy.review.states.NONE}</span>
        )}
        {review.state && !review.explicit ? (
          <span className="text-xs text-muted-foreground">{copy.review.derived}</span>
        ) : null}
      </div>
      {/* The review badge leads, as in the prototype; changing it is a row of quiet text actions. */}
      <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs">
        {(
          [
            ["REVIEWED", copy.review.markReviewed],
            ["INTERVENED", copy.review.markIntervened],
            ["NEEDS_ATTENTION", copy.review.markNeedsAttention],
          ] as const
        )
          .filter(([target]) => review.state !== target)
          .map(([target, label]) => (
            <button
              key={target}
              type="button"
              disabled={busy}
              onClick={() => void mark(target)}
              className="rounded-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
            >
              {label}
            </button>
          ))}
        <button
          type="button"
          aria-expanded={notesOpen}
          aria-controls={notesPanelID}
          onClick={() => void openNotes()}
          className="rounded-sm font-semibold text-muted-foreground underline-offset-4 hover:text-foreground hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {copy.review.notes} ({review.note_count})
        </button>
      </div>
      {notesOpen ? (
        <div id={notesPanelID} className="space-y-2 rounded-md border border-border p-2" aria-live="polite">
          {(notes ?? []).map((note) => (
            <p key={note.id} className="text-xs text-foreground">
              <span className="font-semibold">{note.author_display_name || copy.unknownActor}</span>
              {" · "}
              <time dateTime={note.created_at}>{formatDateTime(note.created_at, locale)}</time>
              <br />
              <bdi>{note.body}</bdi>
            </p>
          ))}
          <form onSubmit={saveNote} className="flex flex-wrap gap-2">
            <label className="sr-only" htmlFor={noteInputID}>{copy.review.notePlaceholder}</label>
            <Input
              id={noteInputID}
              value={draft}
              maxLength={2000}
              placeholder={copy.review.notePlaceholder}
              onChange={(change) => setDraft(change.target.value)}
            />
            <Button type="submit" size="sm" disabled={busy || !draft.trim()}>{copy.review.saveNote}</Button>
          </form>
        </div>
      ) : null}
      {message ? <p role="alert" className="text-xs font-semibold text-destructive">{message}</p> : null}
    </div>
  );
}
