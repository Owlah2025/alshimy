import type { Metadata } from "next";
import { BackHeader } from "@/components/public/back-header";
import { Breadcrumb } from "@/components/public/breadcrumb";
import { JsonLd } from "@/components/public/json-ld";
import { LessonView } from "@/components/public/lesson-view";
import { PageMain } from "@/components/public/page-main";
import { readLecture } from "@/lib/api/public";
import { categoryHref, lectureHref } from "@/lib/public-links";
import { breadcrumbData, recordingData } from "@/lib/seo/json-ld";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

type Props = { params: Promise<{ slug: string }> };

const { lectures } = strings.public.library;

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const [lecture, site] = await Promise.all([readLecture((await params).slug), getSite()]);
  return pageMetadata(site, {
    title: `${lecture.title} · ${lecture.type.name}`,
    path: lectureHref(lecture.slug),
    description: lecture.description,
    image: lecture.share_image_url,
  });
}

/** `/lectures/{slug}`: the lesson's page without a number, a list, a previous or a next (Lesson artboard, FR-010). */
export default async function LecturePage({ params }: Props) {
  const [lecture, site] = await Promise.all([readLecture((await params).slug), getSite()]);
  const path = lectureHref(lecture.slug);
  const steps = [
    { name: lectures, path: "/lectures" },
    { name: lecture.category.name, path: categoryHref(lecture.category.slug) },
  ];

  return (
    <>
      <JsonLd things={[recordingData(site, lecture), breadcrumbData([...steps, { name: lecture.title, path }])]} />
      <BackHeader href="/lectures" label={strings.public.lectures.back} name={lectures} place={lecture.type.name} />
      <PageMain className="pt-3 lg:pb-14 lg:pt-5">
        <Breadcrumb steps={steps} current={lecture.title} />
        {/* As wide as a lesson beside its list. */}
        <div className="lg:max-w-[784px]">
          <LessonView item={lecture} path={path} context={lecture.type.name} mosqueName={site.mosqueName} />
        </div>
      </PageMain>
    </>
  );
}
