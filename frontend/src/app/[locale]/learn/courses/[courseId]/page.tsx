import Link from "next/link";
import { ArrowLeft, ArrowRight, Play } from "lucide-react";
import {
  AccessUntil,
  LearningCompletionSummary,
  LearningProgressSummary,
  LearningStatusBadge,
  LearningUnavailable,
  MaterialsInline,
} from "@/components/learning/learning-views";
import { CourseCurriculum } from "@/components/learning/course-curriculum";
import {
  courseCurriculum,
  courseIsStarted,
  resumeLessonID,
} from "@/components/learning/curriculum-model";
import { requestCourseAnnouncementsServer, requestCourseHomeServer } from "@/lib/api/learning-server";
import type { CourseAnnouncement } from "@/lib/api/learning";
import { ar } from "@/lib/i18n/dictionaries/ar";
import { en } from "@/lib/i18n/dictionaries/en";
import { LearningShell } from "@/components/learning/learning-shell";
import { ReportTargetActions } from "@/components/learning/report-content-dialog";
import { courseReportTargets } from "@/components/learning/report-targets";
import { reportLabels } from "@/components/learning/report-labels";
import { Button } from "@/components/ui/button";
import { Breadcrumbs } from "@/components/layout/breadcrumbs";
import {
  accessLabels,
  completionLabels,
  curriculumLabels,
  learningStatusDetail,
  sectionAccessScope,
  learningStatusLabel,
  materialsLabels,
  progressLabels,
  shellLabels,
  unavailableLabels,
} from "@/components/learning/learning-label-sets";

export const dynamic = "force-dynamic";
export const revalidate = 0;

/**
 * The Course a Student is inside: how far they have got, and everything it contains.
 *
 * The contents are the page. The header states the Course, what its access means in words, and the
 * one progress figure the server computes — then gets out of the way, because a Student arriving
 * here is choosing a Lesson, not reading a summary.
 */
export default async function CourseHomePage({
  params,
  searchParams,
}: {
  params: Promise<{ locale: string; courseId: string }>;
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
	const { locale: requestedLocale, courseId } = await params;
	const pageParam = (await searchParams).page;
	const parsedPage = typeof pageParam === "string" ? Number.parseInt(pageParam, 10) : 1;
	const page = Number.isFinite(parsedPage) ? Math.max(1, parsedPage) : 1;
  const locale = requestedLocale === "en" ? "en" : "ar";
  const dictionary = locale === "ar" ? ar : en;
  const shell = shellLabels(dictionary);
  const Backward = locale === "ar" ? ArrowRight : ArrowLeft;
  try {
    const [course, announcementResult] = await Promise.all([
      requestCourseHomeServer(courseId, locale),
      requestCourseAnnouncementsServer(courseId, locale, page)
        .then((p) => ({ announcements: p.items as CourseAnnouncement[], failed: false, hasMore: p.has_more }))
        .catch(() => ({ announcements: [] as CourseAnnouncement[], failed: true, hasMore: false })),
    ]);
    const { announcements, failed: announcementsFailed, hasMore: announcementsHaveMore } = announcementResult;
    const sections = courseCurriculum(course.sections);
    // The one way into the learning experience from here. There is no second player on this page:
    // the Lesson route is the canonical addressable surface and this control simply chooses which
    // Lesson to open, from the server's own ordering and the server's own per-Lesson flags.
    const entryLessonID = course.learning_status === "active" ? resumeLessonID(sections) : null;
    const started = courseIsStarted(sections);

    // Materials are composed here, on the server, and handed to the contents already built. The
    // download paths, the file names and the decision that access even permits a download all stay
    // on this side of the boundary; the contents component receives a subtree, never a material.
    const materialsByLesson =
      course.learning_status === "active"
        ? Object.fromEntries(
            course.sections.flatMap((section) =>
              section.lessons
                .filter((lesson) => lesson.resources.length > 0 || lesson.lab_materials.length > 0)
                .map((lesson) => [
                  lesson.lesson_id,
                  <MaterialsInline
                    key={lesson.lesson_id}
                    resources={lesson.resources}
                    labMaterials={lesson.lab_materials}
                    labels={materialsLabels(dictionary.learning)}
                    locale={locale}
                  />,
                ]),
            ),
          )
        : undefined;

    return (
      <LearningShell locale={locale} dir={locale === "ar" ? "rtl" : "ltr"} labels={shell}>
        {/* The V3 prototype's Course home (screen 29): the workspace page frame, a trail back to
            My learning, and the sections as cards below. */}
        <div className="mx-auto w-full max-w-[1240px] px-4 pb-[72px] pt-4 md:px-7 md:pb-16 md:pt-5">
          <Breadcrumbs
            label={dictionary.nav.breadcrumb}
            locale={locale}
            items={[
              { label: dictionary.learning.dashboardTitle, href: `/${locale}/learn/dashboard` },
              { label: course.title },
            ]}
          />

          <header className="mt-2.5 flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
            <div className="min-w-0 flex-1">
              <h1 className="text-balance font-display text-[1.6rem] font-bold leading-tight text-foreground">
                {course.title}
              </h1>
              <div className="mt-2">
                <LearningStatusBadge
                  status={course.learning_status}
                  label={learningStatusLabel(course.learning_status, dictionary.learning)}
                  detail={learningStatusDetail(course.learning_status, dictionary.learning, sectionAccessScope(course.sections))}
                />
              </div>
              <div className="mt-3 max-w-sm">
                <LearningProgressSummary
                  progress={course.progress}
                  labels={progressLabels(dictionary.learning)}
                  locale={locale}
                />
                <AccessUntil
                  className="mt-1.5 text-xs"
                  expiresAt={course.expires_at}
                  labels={accessLabels(dictionary.learning)}
                  locale={locale}
                />
                {course.completion ? (
                  <LearningCompletionSummary
                    className="mt-3"
                    completion={course.completion}
                    labels={completionLabels(dictionary.learning)}
                    locale={locale}
                  />
                ) : null}
              </div>
            </div>
            {/* One control, beside the title, so a Student returning to a Course does not have to
                find their place in a forty-Lesson list to carry on. It is a link to the canonical
                Lesson route — the same destination as the matching row below it — so there is
                exactly one learning surface and this is a shortcut into it. */}
            {entryLessonID ? (
              <Button asChild data-testid="enter-course">
                <Link href={`/${locale}/learn/courses/${course.course_id}/lessons/${entryLessonID}`}>
                  <Play aria-hidden className="fill-current" />
                  {started ? dictionary.learning.continueCourse : dictionary.learning.startCourse}
                </Link>
              </Button>
            ) : null}
          </header>

          {/* The contents are a navigation landmark — they are a named list of routes into the
              Course, which is what a Student uses them for — and the sections are the page's own
              second level, so the disclosure triggers are `h2` with no separate heading above them
              competing for the same rank. */}
          <p className="mt-6 text-xs text-muted-foreground">{dictionary.learning.completionAutomatic}</p>
          <nav aria-label={dictionary.learning.courseOutline} className="mt-2">
            <CourseCurriculum
              courseID={course.course_id}
              locale={locale}
              sections={sections}
              labels={curriculumLabels(dictionary.learning)}
              headingLevel="h2"
              materialsByLesson={materialsByLesson}
              variant="cards"
            />
          </nav>

          <section aria-labelledby="course-announcements-title" className="mt-6 rounded-lg border border-border bg-card p-5 shadow-sm">
            <div className="flex flex-wrap items-baseline justify-between gap-3">
              <h2 id="course-announcements-title" className="font-display text-lg font-bold text-foreground">
                {dictionary.learning.announcementsTitle}
              </h2>
            </div>
            {announcementsFailed ? (
              <p role="alert" className="mt-3 text-sm leading-6 text-destructive">{dictionary.learning.announcementsLoadFailed}</p>
            ) : announcements.length === 0 ? (
              <p className="mt-3 text-sm leading-6 text-muted-foreground">{dictionary.learning.announcementsEmpty}</p>
            ) : (
              <div className="mt-4 space-y-4">
                {announcements.map((announcement) => (
                  <article key={announcement.id} className="border-t border-border/70 pt-4 first:border-t-0 first:pt-0">
                    <div className="flex flex-wrap items-baseline justify-between gap-2">
                      <h3 className="font-display font-bold text-foreground">{announcement.title}</h3>
                      <time className="text-xs text-muted-foreground" dateTime={announcement.published_at}>
                        {new Intl.DateTimeFormat(locale === "ar" ? "ar" : "en", { dateStyle: "medium" }).format(new Date(announcement.published_at))}
                      </time>
                    </div>
                    <p className="mt-2 whitespace-pre-wrap text-sm leading-7 text-foreground">{announcement.body}</p>
                  </article>
                ))}
              </div>
            )}
			{!announcementsFailed && (announcementsHaveMore || page > 1) ? (
				<div className="mt-4 flex flex-wrap gap-4 text-sm text-muted-foreground">
					{page > 1 ? (
						<Link href={`/${locale}/learn/courses/${course.course_id}?page=${page - 1}`} className="underline underline-offset-4 hover:text-foreground">
							{dictionary.learning.announcementsPrevious}
						</Link>
					) : null}
					{announcementsHaveMore ? (
						<Link href={`/${locale}/learn/courses/${course.course_id}?page=${page + 1}`} className="underline underline-offset-4 hover:text-foreground">
							{dictionary.learning.announcementsMore}
						</Link>
					) : null}
				</div>
			) : null}
          </section>

          {/* Offered only when this active read issued a COURSE context (D-065). With no target the
              client component is not mounted at all, so no report copy enters the payload either. */}
          {courseReportTargets(course).length > 0 ? (
            <div className="mt-8">
              <ReportTargetActions
                targets={courseReportTargets(course)}
                scopePrefix={course.course_id}
                locale={locale}
                labels={reportLabels(dictionary.learning)}
              />
            </div>
          ) : null}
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
