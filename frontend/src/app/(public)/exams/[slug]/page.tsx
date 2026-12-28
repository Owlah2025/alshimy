import type { Metadata } from "next";
import { ExamEntry } from "@/components/exams/exam-entry";
import { BackHeader } from "@/components/public/back-header";
import { Breadcrumb } from "@/components/public/breadcrumb";
import { JsonLd } from "@/components/public/json-ld";
import { PageMain } from "@/components/public/page-main";
import { readExam } from "@/lib/api/public";
import { examFacts, examRules } from "@/lib/exams/about";
import { countOf } from "@/lib/formatters/count";
import { examHref, seriesHref } from "@/lib/public-links";
import { breadcrumbData } from "@/lib/seo/json-ld";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

type Props = { params: Promise<{ slug: string }> };

const words = strings.exams;

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const [exam, site] = await Promise.all([readExam((await params).slug), getSite()]);
  return pageMetadata(site, {
    title: words.heading(exam.series.title),
    path: examHref(exam.series.slug),
    description: examFacts(exam),
    image: exam.series.image,
  });
}

/** `/exams/{slug}`: the rules of a series' exam and the way into it (Exam artboard, first state). No text of a question. */
export default async function ExamPage({ params }: Props) {
  const exam = await readExam((await params).slug);
  const { series } = exam;
  const steps = [{ name: words.title, path: "/exams" }];
  const facts: [string, string][] = [
    [words.rules.questions, String(exam.questions)],
    [words.rules.duration, countOf(exam.duration_min, "minute")],
    [words.rules.pass, `${exam.pass_pct}%`],
    [words.rules.attempts, String(exam.max_attempts)],
  ];
  return (
    <>
      <JsonLd things={[breadcrumbData([...steps, { name: series.title, path: examHref(series.slug) }])]} />
      <BackHeader href={seriesHref(series.slug)} label={words.back} place={words.heading(series.title)} />
      <PageMain
        className="pt-4 lg:max-w-[768px] lg:pt-6"
        lead={
          <header className="bg-pattern text-sh-ivory" data-testid="pattern-band">
            <div className="mx-auto w-full px-5 py-6 lg:max-w-[768px] lg:px-6 lg:py-10">
              <p className="text-caption text-sh-gold-300">{words.rules.eyebrow}</p>
              <h1 className="mt-1.5 text-[30px] leading-[1.35] text-white lg:text-display">{series.title}</h1>
            </div>
          </header>
        }
      >
        <Breadcrumb steps={steps} current={series.title} />
        <dl aria-label={words.rules.aria} className="grid grid-cols-2 gap-2.5 lg:mt-4 lg:grid-cols-4">
          {facts.map(([name, value]) => (
            <div key={name} className="rounded-lg border border-border bg-card p-3">
              <dt className="text-xs text-muted-foreground">{name}</dt>
              <dd className="text-lg font-bold text-heading">{value}</dd>
            </div>
          ))}
        </dl>
        <p className="mt-3 rounded-lg border border-sh-gold-500/40 bg-badge-ongoing px-3.5 py-3 text-sm leading-[1.8] text-sh-ink-600 dark:text-muted-foreground">
          {examRules(exam)}
        </p>
        <ExamEntry exam={exam} />
      </PageMain>
    </>
  );
}
