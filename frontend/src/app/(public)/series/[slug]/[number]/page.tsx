import type { Metadata } from "next";
import { BackHeader } from "@/components/public/back-header";
import { PageMain } from "@/components/public/page-main";
import { readLesson } from "@/lib/api/public";
import { seriesHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";

type Props = { params: Promise<{ slug: string; number: string }> };

async function read({ params }: Props) {
  const { slug, number } = await params;
  return readLesson(slug, number);
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  const lesson = await read(props);
  return { title: `${lesson.title} · ${lesson.series.title}` };
}

/** `/series/{slug}/{number}` (Lesson and LessonDesktop artboards). */
export default async function LessonPage(props: Props) {
  const lesson = await read(props);
  return (
    <>
      <BackHeader href={seriesHref(lesson.series.slug)} label={strings.public.backToSeries} name={lesson.series.title} />
      <PageMain>
        <h1 className="text-h1 text-heading">{lesson.title}</h1>
      </PageMain>
    </>
  );
}
