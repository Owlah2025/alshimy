"use client";

import Link from "next/link";
import { BarChart3, ChevronLeft, CircleCheck, Clock, Megaphone, Pencil, Plus, Rocket, TriangleAlert, UserRound, Users } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { describeApiError } from "@/lib/api/api-error";
import {
  getInstructorDashboard,
  type InstructorAlert,
  type InstructorDashboard as InstructorDashboardData,
  type InstructorDashboardCourse,
} from "@/lib/api/instructor";
import { useLocale } from "@/lib/i18n/locale-provider";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { LoadingState } from "@/components/common/loading-state";
import { WorkspacePage, WorkspacePageHeader } from "@/components/layout/workspace-page";
import { Breadcrumbs } from "@/components/layout/breadcrumbs";
import { V3Badge } from "@/components/v3/v3-badge";
import { useSessionView } from "@/lib/identity/use-session";
import { canManageCourseAnnouncements } from "./dashboard-course-actions";

function titleFor(course: InstructorDashboardCourse, locale: "ar" | "en", fallback: string): string {
  const title = locale === "ar" ? course.title_ar : course.title_en;
  return title.trim() || fallback;
}

function percent(value: number): string {
  return `${Math.round(value)}%`;
}

function alertCopy(alert: InstructorAlert, labels: typeof import("@/lib/i18n/dictionaries/en").en.instructor.dashboard): string {
  switch (alert.kind) {
    case "CHANGES_REQUESTED":
      return labels.changesRequested;
    case "AWAITING_REVIEW":
      return labels.awaitingReview;
    case "MEDIA_PROCESSING_FAILED":
      return labels.mediaProcessingFailed;
    case "PROFILE_CHANGES_REQUESTED":
      return labels.profileChangesRequested;
    default:
      return labels.alertsHeading;
  }
}

function CourseActions({ course, labels, locale }: { course: InstructorDashboardCourse; labels: typeof import("@/lib/i18n/dictionaries/en").en.instructor.dashboard; locale: "ar" | "en" }) {
  const base = `/${locale}/instructor/courses/${encodeURIComponent(course.course_id)}`;
  const actions = [
    { href: base, label: labels.edit, icon: Pencil },
    { href: `${base}/analytics`, label: labels.analytics, icon: BarChart3 },
    { href: `${base}/students`, label: labels.students, icon: Users },
    ...(canManageCourseAnnouncements(course)
      ? [{ href: `${base}/announcements`, label: labels.announcements, icon: Megaphone }]
      : []),
  ];
  return (
    <div className="flex flex-wrap gap-2">
      {actions.map(({ href, label, icon: Icon }, index) => (
        <Button key={href} asChild size="sm" variant={index === 0 ? "default" : "outline"}>
          <Link href={href}>
            <Icon aria-hidden />
            {label}
          </Link>
        </Button>
      ))}
    </div>
  );
}

type DashboardLabels = typeof import("@/lib/i18n/dictionaries/en").en.instructor.dashboard;

function Kpi({ label, value, testID }: { label: string; value: string | number; testID: string }) {
  return (
    <div className="rounded-lg border border-border bg-card p-[18px] shadow-sm" data-testid={testID}>
      <p className="text-[0.8rem] text-muted-foreground">{label}</p>
      <p className="mt-1.5 font-display text-[1.7rem] font-bold leading-none text-foreground">{value}</p>
    </div>
  );
}

function AlertRow({ alert, locale, labels }: { alert: InstructorAlert; locale: "ar" | "en"; labels: DashboardLabels }) {
  const href = alert.course_id
    ? `/${locale}/instructor/courses/${encodeURIComponent(alert.course_id)}`
    : `/${locale}/instructor/profile`;
  const failed = alert.kind === "MEDIA_PROCESSING_FAILED" || alert.kind === "CHANGES_REQUESTED";
  const Icon = alert.kind === "MEDIA_PROCESSING_FAILED" ? TriangleAlert : alert.kind === "AWAITING_REVIEW" ? Clock : alert.course_id ? Rocket : UserRound;
  const title = (locale === "ar" ? alert.title_ar : alert.title_en).trim();
  return (
    <li className="border-b border-border last:border-b-0">
      <Link
        href={href}
        className="flex items-center gap-3 px-[18px] py-3 hover:bg-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
        data-testid="dashboard-alert"
      >
        <span
          className={
            failed
              ? "grid size-8 shrink-0 place-items-center rounded-full bg-[#fff4e0] text-[#8a4b00]"
              : "grid size-8 shrink-0 place-items-center rounded-full bg-gx-blue-50 text-primary dark:bg-primary/15"
          }
          aria-hidden
        >
          <Icon className="size-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block font-semibold text-foreground">{alertCopy(alert, labels)}</span>
          <span className="block truncate text-xs text-muted-foreground">
            {title ? <bdi>{title}</bdi> : null}
            {alert.reason ? <> · {alert.reason}</> : null}
          </span>
        </span>
        <ChevronLeft className="size-4 shrink-0 text-muted-foreground ltr:rotate-180" aria-hidden />
      </Link>
    </li>
  );
}

function CourseRow({ course, locale, labels }: { course: InstructorDashboardCourse; locale: "ar" | "en"; labels: DashboardLabels }) {
  const title = titleFor(course, locale, labels.untitled);
  const status = labels.statuses[course.lifecycle as keyof typeof labels.statuses] ?? course.lifecycle;
  return (
    <li className="space-y-2 border-b border-border px-[18px] py-3.5 last:border-b-0" data-testid="dashboard-course">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="min-w-0 font-semibold text-foreground">
          <bdi>{title}</bdi>
        </p>
        <V3Badge tone={course.lifecycle === "PUBLISHED" ? "live" : "draft"}>{status}</V3Badge>
      </div>
      <p className="text-xs text-muted-foreground">
        {labels.enrollments}: {course.enrollments} · {labels.active7d}: {course.learning_active_students_7d} ·{" "}
        {labels.averageProgress}: {percent(course.average_progress)} · {labels.completions}: {course.completions}
        {course.media_processing_failures > 0 ? <> · {labels.mediaFailures}: {course.media_processing_failures}</> : null}
      </p>
      {course.latest_change_request_reason ? (
        <p className="whitespace-pre-wrap rounded-md bg-[#fdecea] px-3 py-2 text-xs text-foreground">
          <strong>{labels.changesRequested}: </strong>
          {course.latest_change_request_reason}
        </p>
      ) : null}
      <CourseActions course={course} labels={labels} locale={locale} />
    </li>
  );
}

function DashboardContent({ data, locale, labels }: { data: InstructorDashboardData; locale: "ar" | "en"; labels: DashboardLabels }) {
  const courses = data.courses;
  const published = courses.filter((course) => course.lifecycle === "PUBLISHED").length;
  const students = courses.reduce((total, course) => total + course.enrollments, 0);
  const active = courses.reduce((total, course) => total + course.learning_active_students_7d, 0);
  const failures = courses.reduce((total, course) => total + course.media_processing_failures, 0);
  return (
    <>
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Kpi label={labels.kpiPublished} value={published} testID="kpi-published" />
        <Kpi label={labels.kpiStudents} value={students} testID="kpi-students" />
        <Kpi label={labels.active7d} value={active} testID="kpi-active" />
        <Kpi label={labels.mediaFailures} value={failures} testID="kpi-media-failures" />
      </div>
      <div className="grid items-start gap-4 lg:grid-cols-2">
        <section className="rounded-lg border border-border bg-card shadow-sm" aria-labelledby="dashboard-alerts-title">
          <div className="border-b border-border px-[18px] py-3.5">
            <h2 id="dashboard-alerts-title" className="font-display text-base font-bold text-foreground">
              {labels.alertsHeading}
            </h2>
          </div>
          {data.alerts.length === 0 ? (
            <EmptyState density="compact" icon={<CircleCheck className="size-9 text-gx-ink-400" aria-hidden />} title={labels.noAlerts} />
          ) : (
            <ul>
              {data.alerts.map((alert, index) => (
                <AlertRow key={`${alert.kind}-${alert.course_id ?? "profile"}-${index}`} alert={alert} locale={locale} labels={labels} />
              ))}
            </ul>
          )}
        </section>
        <section className="rounded-lg border border-border bg-card shadow-sm" aria-labelledby="dashboard-courses-title">
          <div className="flex items-center justify-between gap-3 border-b border-border px-[18px] py-3.5">
            <h2 id="dashboard-courses-title" className="font-display text-base font-bold text-foreground">
              {labels.coursesHeading}
            </h2>
            <Link href={`/${locale}/instructor/courses`} className="text-sm font-medium text-primary hover:underline">
              {labels.viewAll}
            </Link>
          </div>
          {courses.length === 0 ? (
            <EmptyState density="compact" title={labels.emptyTitle} description={labels.emptyBody} />
          ) : (
            <ul>
              {courses.map((course) => <CourseRow key={course.course_id} course={course} locale={locale} labels={labels} />)}
            </ul>
          )}
        </section>
      </div>
    </>
  );
}

export function InstructorDashboard() {
  const { locale, t } = useLocale();
  const labels = t.instructor.dashboard;
  const session = useSessionView();
  const [data, setData] = useState<InstructorDashboardData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useMemo(() => async () => {
    setLoading(true);
    setError(null);
    try {
      setData(await getInstructorDashboard(locale));
    } catch (cause) {
      setError(describeApiError(cause, locale));
    } finally {
      setLoading(false);
    }
  }, [locale]);

  useEffect(() => { void load(); }, [load]);

  const name = session?.display_name?.trim();
  return (
    <WorkspacePage className="space-y-4">
      <WorkspacePageHeader
        breadcrumb={
          <Breadcrumbs
            label={t.nav.breadcrumb}
            locale={locale}
            items={[{ label: t.instructor.v3.crumbInstructor, href: `/${locale}/instructor` }, { label: labels.crumbOverview }]}
          />
        }
        title={name ? labels.welcomeNamed.replace("{name}", name) : labels.welcome}
        description={labels.glance}
        actions={
          <Button asChild>
            <Link href={`/${locale}/instructor/courses?new=1`} data-testid="dashboard-new-course">
              <Plus aria-hidden />
              {labels.newCourse}
            </Link>
          </Button>
        }
      />
      {loading ? <LoadingState label={labels.loading} /> : null}
      {!loading && error ? <ErrorState title={labels.loadFailed} detail={error} retryLabel={labels.retry} onRetry={() => void load()} /> : null}
      {!loading && !error && data ? <DashboardContent data={data} locale={locale} labels={labels} /> : null}
    </WorkspacePage>
  );
}
