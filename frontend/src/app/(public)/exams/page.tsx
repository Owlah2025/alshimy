import type { Metadata } from "next";
import Link from "next/link";
import { EmptyState } from "@/components/common/empty-state";
import { ExamCard } from "@/components/exams/exam-card";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { Button } from "@/components/ui/button";
import { readExams } from "@/lib/api/public";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

const words = strings.exams;

export async function generateMetadata(): Promise<Metadata> {
  return pageMetadata(await getSite(), { title: words.title, path: "/exams", description: words.description });
}

/** `/exams`: the exams that anybody can begin now (D11). */
export default async function ExamsPage() {
  const exams = await readExams();
  return (
    <>
      <PageHeader title={words.title} />
      <PageMain>
        {exams.length === 0 ? (
          <EmptyState
            headingLevel={2}
            title={words.empty}
            action={
              <Button asChild variant="secondary" size="sm">
                <Link href="/series">{words.allSeries}</Link>
              </Button>
            }
          />
        ) : (
          <ul className="grid gap-3 md:grid-cols-2 lg:gap-5">
            {exams.map((exam) => (
              <li key={exam.series.slug}>
                <ExamCard exam={exam} named />
              </li>
            ))}
          </ul>
        )}
      </PageMain>
    </>
  );
}
