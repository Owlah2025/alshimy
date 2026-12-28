import type { Metadata } from "next";
import { answersSection, isOpen } from "@/components/layout/navigation";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { AskCard } from "@/components/questions/ask-card";
import { AskForm } from "@/components/questions/ask-form";
import { readIntake } from "@/lib/api/public";
import { countOf } from "@/lib/formatters/count";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

const words = strings.public.ask;
const title = strings.layout.askSheikh;

export async function generateMetadata(): Promise<Metadata> {
  return pageMetadata(await getSite(), { title, path: "/ask" });
}

/**
 * `/ask` (Ask artboard; D1, D4). The introduction is the sheikh's own text, as he wrote it, and is not there
 * until he did. While the intake is closed, its message stands in the place of the form.
 */
export default async function AskPage() {
  const intake = await readIntake();
  return (
    <>
      <PageHeader title={title} narrow link={isOpen(answersSection) ? { href: answersSection.href, label: words.answers } : undefined} />
      <PageMain className="flex flex-col gap-4 pt-4 lg:max-w-[768px]">
        {intake.open ? (
          <>
            {intake.intro ? (
              <p className="whitespace-pre-line break-words rounded-lg border border-border bg-card p-3.5 text-[15px] leading-[1.85]" data-testid="ask-intro">
                {intake.intro}
              </p>
            ) : null}
            <p className="rounded-lg border border-sh-gold-300 bg-sh-gold-50 px-3.5 py-3 text-sm leading-[1.75] text-sh-ink-600 dark:border-border dark:bg-card dark:text-foreground">
              {words.note(countOf(intake.daily_limit, "question"))}
            </p>
            <AskForm intake={intake} />
          </>
        ) : (
          <AskCard text={intake.message ?? words.closed} />
        )}
      </PageMain>
    </>
  );
}
