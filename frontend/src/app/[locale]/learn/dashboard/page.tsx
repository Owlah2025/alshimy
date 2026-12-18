import Link from "next/link";
import { GraduationCap, Play } from "lucide-react";
import {
  AccessUntil,
  LearningCompletionSummary,
  LearningProgressSummary,
  LearningStatusBadge,
  LearningUnavailable,
} from "@/components/learning/learning-views";
import {
  accessLabels,
  completionLabels,
  learningStatusDetail,
  learningStatusLabel,
  progressLabels,
  shellLabels,
  unavailableLabels,
} from "@/components/learning/learning-label-sets";
import { LearningShell } from "@/components/learning/learning-shell";
import { LearningCourseFilters } from "@/components/learning/learning-course-filters";
import { courseOwnership } from "@/components/learning/course-ownership";
import { CourseCover } from "@/components/v3/course-cover";
import { V3Badge } from "@/components/v3/v3-badge";
import { requestLearningDashboardServer, requestStudentCourseAccessServer } from "@/lib/api/learning-server";
import { hasPendingAccess, pendingAccessSummary } from "@/components/learning/pending-access-summary";
import { ar } from "@/lib/i18n/dictionaries/ar";
import { en } from "@/lib/i18n/dictionaries/en";
import { AcademicProfilePrompt } from "@/components/learning/academic-profile-prompt";
import { ContactNumberPrompt } from "@/components/contact/contact-number-prompt";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { EmptyState } from "@/components/common/empty-state";

export const dynamic = "force-dynamic";
export const revalidate = 0;

/**
 * The Student's home.
 *
 * # WHAT THIS SCREEN IS FOR
 *
 * One question: *what should I learn next?* The answer the product can actually give is the
 * server's continue-learning pointer, so that is the first thing on the page and the only thing
 * styled as the primary action. Everything below it — anything waiting on someone else, then the
 * Courses themselves — is context for when the answer is "something else today".
 *
 * There are no study statistics here, and no room made for any. The server knows how many Lessons a
 * Student has completed and nothing more: no watch time, no streak, no time remaining. A dashboard
 * of tiles would have had to invent the rest.
 */
export default async function LearningDashboardPage({ params }: { params: Promise<{ locale: string }> }) {
  const { locale: requestedLocale } = await params;
  const locale = requestedLocale === "en" ? "en" : "ar";
  const dictionary = locale === "ar" ? ar : en;
  const shell = shellLabels(dictionary);
  try {
    // Issued together rather than in sequence: the pending summary is secondary information and
    // must not add a second serial round trip to the Course list every Student already waits for.
    // The access read resolves to null on failure, so only the Course list can fail this page.
    const [dashboard, access] = await Promise.all([
      requestLearningDashboardServer(locale),
      requestStudentCourseAccessServer(locale),
    ]);
    const pending = pendingAccessSummary(access?.items);
    return (
      <LearningShell locale={locale} dir={locale === "ar" ? "rtl" : "ltr"} labels={shell}>
        {/* The V3 prototype's "My learning" (D-119 item 13): the workspace page frame, then a card
            per Course with its generated cover, what the Student owns of it, and its progress. */}
        <div className="mx-auto w-full max-w-[1240px] px-4 pb-[72px] pt-4 md:px-7 md:pb-16 md:pt-5">
          <header className="mb-5">
            <h1 className="text-balance font-display text-[1.6rem] font-bold leading-tight text-foreground">
              {dictionary.learning.dashboardTitle}
            </h1>
            <p className="mt-1 max-w-[70ch] text-[15px] leading-relaxed text-muted-foreground">
              {dictionary.learning.dashboardIntro}
            </p>
          </header>

          {/* Academic profile invitation and the D-117 contact reminder. Cards on a page the Student
              already reached, never a redirect or a gate, and each renders only while it applies. */}
          <div className="space-y-4 empty:hidden">
            <div className="empty:hidden">
              <ContactNumberPrompt />
            </div>
            <AcademicProfilePrompt />
          </div>

          {/* Continue learning. The server chooses the target from Progress and only returns one the
              Student may currently open, so this can never point somewhere they would be refused.
              Playback position stays the Lesson Player's business. */}
          {dashboard.resume ? (
            <section
              data-testid="continue-learning"
              aria-labelledby="continue-learning-title"
              className="mt-5 flex flex-wrap items-center justify-between gap-x-5 gap-y-3 rounded-lg border border-border bg-card px-[18px] py-3.5 shadow-sm"
            >
              <div className="min-w-0">
                <h2
                  id="continue-learning-title"
                  className="font-display text-[0.78rem] font-bold uppercase tracking-wide text-primary"
                >
                  {dashboard.resume.started
                    ? dictionary.learning.resumeHeading
                    : dictionary.learning.resumeStartHeading}
                </h2>
                <p data-testid="continue-learning-course" className="mt-0.5 font-display text-[1.02rem] font-bold text-foreground">
                  {dashboard.resume.course_title}
                </p>
                <p data-testid="continue-learning-lesson" className="text-sm text-muted-foreground">
                  {dictionary.learning.resumeLesson}: {dashboard.resume.lesson_title}
                </p>
              </div>
              <Button asChild size="sm">
                <Link
                  href={`/${locale}/learn/courses/${dashboard.resume.course_id}/lessons/${dashboard.resume.lesson_id}`}
                  data-testid="continue-learning-action"
                >
                  <Play aria-hidden className="size-4" />
                  {dashboard.resume.started
                    ? dictionary.learning.resumeAction
                    : dictionary.learning.resumeStartAction}
                </Link>
              </Button>
            </section>
          ) : null}

          {/* Pending Course access. Counts only, and each line names the actor who is holding
              things up. The Access page owns the detail, so nothing here exposes a Course or
              invitation identifier, or any lifecycle vocabulary. */}
          {hasPendingAccess(pending) ? (
            <section data-testid="pending-access-summary" aria-labelledby="pending-access-title" className="mt-6">
              <Card className="p-5">
                <h2 id="pending-access-title" className="font-display text-lg font-bold text-foreground">
                  {dictionary.learning.pendingAccessTitle}
                </h2>
                {pending.actionRequired > 0 ? (
                  <p data-testid="pending-access-action-required" className="mt-2 font-semibold text-foreground">
                    {pending.actionRequired === 1
                      ? dictionary.learning.accessActionRequiredOne
                      : `${pending.actionRequired} ${dictionary.learning.accessActionRequiredMany}`}
                  </p>
                ) : null}
                {pending.awaitingApproval > 0 ? (
                  <p data-testid="pending-access-awaiting-approval" className="mt-2 text-muted-foreground">
                    {pending.awaitingApproval === 1
                      ? dictionary.learning.pendingAccessOne
                      : `${pending.awaitingApproval} ${dictionary.learning.pendingAccessMany}`}
                  </p>
                ) : null}
                <Button asChild variant="outline" size="sm" className="mt-4">
                  <Link href={`/${locale}/access`} data-testid="pending-access-action">
                    {dictionary.learning.pendingAccessAction}
                  </Link>
                </Button>
              </Card>
            </section>
          ) : null}

          {/* The Courses are the page's own second level, so each card's title is its `h2` and the
              region is named rather than headed. A separate "My courses" heading above them would
              claim the same rank as the Courses it introduces. */}
          <section aria-label={dictionary.learning.myCourses} className="mt-10">
            {dashboard.courses.length === 0 ? (
              <EmptyState
                className="mt-4"
                icon={<GraduationCap aria-hidden />}
                title={dictionary.learning.emptyTitle}
                description={dictionary.learning.emptyBody}
                action={
                  <Button asChild variant="outline">
                    <Link href={`/${locale}/access`}>{dictionary.learning.emptyAction}</Link>
                  </Button>
                }
              />
            ) : (
              <LearningCourseFilters
                labels={{
                  filterLabel: dictionary.learning.courseFilterLabel,
                  inProgress: dictionary.learning.inProgressTab,
                  completed: dictionary.learning.completedTab,
                  all: dictionary.learning.allTab,
                  empty: dictionary.learning.noFilteredCourses,
                }}
                cards={dashboard.courses.map((course) => {
                  const completed = Boolean(course.completion);
                  const resumeHref = course.resume_lesson_id
                    ? `/${locale}/learn/courses/${course.course_id}/lessons/${course.resume_lesson_id}`
                    : `/${locale}/learn/courses/${course.course_id}`;
                  const ownership = courseOwnership(course.access, dictionary.learning);
                  return {
                    key: course.course_id,
                    completed,
                    learningStatus: course.learning_status,
                    content: (
                      <article className="flex h-full flex-col rounded-lg border border-border bg-card text-foreground shadow-sm">
                        <div className="px-3 pt-3">
                          <CourseCover courseID={course.course_id} title={course.title} />
                        </div>
                        <div className="flex flex-1 flex-col gap-2 px-4 pb-4 pt-3.5">
                          <h2 className="font-display text-[1.02rem] font-bold leading-tight text-foreground">{course.title}</h2>
                          <div className="flex flex-wrap items-center gap-1.5">
                            {ownership ? (
                              <V3Badge
                                tone={ownership.kind === "COURSE" ? "live" : "info"}
                                data-testid="course-ownership"
                                data-ownership={ownership.kind}
                              >
                                {ownership.label}
                              </V3Badge>
                            ) : null}
                            <LearningStatusBadge
                              status={course.learning_status}
                              label={learningStatusLabel(course.learning_status, dictionary.learning)}
                              detail={learningStatusDetail(course.learning_status, dictionary.learning, ownership?.kind ?? "COURSE")}
                            />
                          </div>
                          {ownership?.hint ? <span className="text-xs text-muted-foreground">{ownership.hint}</span> : null}
                          {course.completion ? (
                            <LearningCompletionSummary
                              completion={course.completion}
                              labels={completionLabels(dictionary.learning)}
                              locale={locale}
                            />
                          ) : null}
                          <LearningProgressSummary
                            className="mt-1"
                            progress={course.progress}
                            labels={progressLabels(dictionary.learning)}
                            locale={locale}
                          />
                          <AccessUntil
                            className="text-xs"
                            expiresAt={course.expires_at}
                            labels={accessLabels(dictionary.learning)}
                            locale={locale}
                          />
                          <div className="mt-auto flex flex-wrap gap-2 pt-2">
                            <Button asChild size="sm">
                              <Link href={resumeHref}>
                                <Play aria-hidden className="size-4" />
                                {course.resume_lesson_id ? dictionary.learning.resumeAction : dictionary.learning.openCourse}
                              </Link>
                            </Button>
                            {course.resume_lesson_id ? (
                              <Button asChild variant="outline" size="sm">
                                <Link href={`/${locale}/learn/courses/${course.course_id}`}>{dictionary.learning.allLessons}</Link>
                              </Button>
                            ) : null}
                          </div>
                        </div>
                      </article>
                    ),
                  };
                })}
              />
            )}
          </section>
        </div>
      </LearningShell>
    );
  } catch {
    return (
      <LearningShell locale={locale} dir={locale === "ar" ? "rtl" : "ltr"} labels={shell}>
        <div className="mx-auto max-w-3xl px-5 py-10 sm:px-6">
          <LearningUnavailable labels={unavailableLabels(dictionary.learning)} />
        </div>
      </LearningShell>
    );
  }
}
