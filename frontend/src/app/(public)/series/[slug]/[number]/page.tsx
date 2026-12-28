import type { Metadata } from "next";
import { ExamCard } from "@/components/exams/exam-card";
import { BackHeader } from "@/components/public/back-header";
import { Breadcrumb } from "@/components/public/breadcrumb";
import { JsonLd } from "@/components/public/json-ld";
import { LessonList } from "@/components/public/lesson-list";
import { LessonView } from "@/components/public/lesson-view";
import { PageMain } from "@/components/public/page-main";
import { PrevNext } from "@/components/public/prev-next";
import { readLesson, readLessons } from "@/lib/api/public";
import { lessonHref, seriesHref } from "@/lib/public-links";
import { breadcrumbData, recordingData } from "@/lib/seo/json-ld";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

type Props = { params: Promise<{ slug: string; number: string }> };

const words = strings.public.lesson;

async function read({ params }: Props) {
  const { slug, number } = await params;
  return readLesson(slug, number);
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  const [lesson, site] = await Promise.all([read(props), getSite()]);
  return pageMetadata(site, {
    title: `${lesson.title} · ${lesson.series.title}`,
    path: lessonHref(lesson.series.slug, lesson.number),
    description: lesson.description || lesson.series.title,
    image: lesson.share_image_url,
  });
}

/** `/series/{slug}/{number}` (Lesson and LessonDesktop artboards). */
export default async function LessonPage(props: Props) {
  const lesson = await read(props);
  const { series, number } = lesson;
  const [lessons, site] = await Promise.all([readLessons(series.slug, { around: number }), getSite()]);
  const path = lessonHref(series.slug, number);
  const steps = [
    { name: strings.layout.items.series, path: "/series" },
    { name: series.title, path: seriesHref(series.slug) },
  ];

  return (
    <>
      <JsonLd things={[recordingData(site, lesson), breadcrumbData([...steps, { name: lesson.title, path }])]} />
      <BackHeader
        href={seriesHref(series.slug)}
        label={strings.public.backToSeries}
        name={series.title}
        place={words.place(number, series.lesson_count)}
      />
      <PageMain className="pt-3 lg:pb-14 lg:pt-5">
        <Breadcrumb steps={steps} current={words.number(number)} />
        <div className="lg:flex lg:items-start lg:gap-7">
          <div className="min-w-0 lg:flex-[999_1_640px]">
            <LessonView item={lesson} path={path} context={series.title} seriesID={series.id} mosqueName={site.mosqueName}>
              {lesson.previous || lesson.next ? (
                <PrevNext seriesSlug={series.slug} previous={lesson.previous} next={lesson.next} />
              ) : null}
            </LessonView>
          </div>
          {/* On a phone the lessons are one press away, on the page of the series; the exam is not. */}
          <aside className={cn("min-w-0 lg:block lg:flex-[1_1_340px]", lesson.exam ? "mt-5 lg:mt-0" : "hidden")}>
            <div className="hidden lg:block">
              <LessonList series={series} lessons={lessons.data} current={number} />
            </div>
            {lesson.exam ? <ExamCard exam={lesson.exam} className="lg:mt-5" /> : null}
          </aside>
        </div>
      </PageMain>
    </>
  );
}
