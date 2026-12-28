import Link from "next/link";
import { answersSection } from "@/components/layout/navigation";
import { Button } from "@/components/ui/button";
import type { QuestionLine } from "@/lib/api/public-types";
import { questionHref } from "@/lib/public-links";
import { lineFacts } from "@/lib/questions/published";
import { strings } from "@/lib/strings";

const words = strings.public.answers;

/**
 * The card «اسأل الشيخ» of the front page (Main and HomeDesktop artboards; D11), with some published questions under it,
 * or beside it from 1024px. The button is gold when the page has no other gold one.
 */
export function AskSection({ questions, perDay, gold }: { questions: QuestionLine[]; perDay: string; gold: boolean }) {
  return (
    <section
      className="flex flex-col gap-3.5 rounded-lg border border-sh-gold-300 bg-sh-gold-50 p-4 dark:border-border dark:bg-card lg:flex-row lg:flex-wrap lg:items-start lg:gap-8 lg:rounded-[20px] lg:p-8"
      data-testid="ask-section"
    >
      <div className="lg:flex-[1_1_300px]">
        <h2 className="text-h2 text-heading lg:text-[32px]">{strings.layout.askSheikh}</h2>
        <p className="mb-3 mt-1 text-sm leading-[1.7] text-sh-ink-600 dark:text-muted-foreground lg:mb-[18px] lg:mt-2 lg:text-base lg:leading-[1.8]">
          <span className="lg:hidden">{words.card.short}</span>
          <span className="hidden lg:inline">{words.card.long(perDay)}</span>
        </p>
        <Button asChild variant={gold ? "gold" : "primary"} size="sm" className="lg:h-12 lg:px-[22px] lg:text-base">
          <Link href="/ask">{words.card.write}</Link>
        </Button>
      </div>
      {questions.length > 0 ? (
        <div className="flex flex-col lg:flex-[2_1_480px] lg:gap-3.5">
          <ul className="flex flex-col lg:grid lg:grid-cols-[repeat(auto-fit,minmax(200px,1fr))] lg:gap-3.5">
            {questions.map((question) => (
              <li key={question.number}>
                <Link
                  href={questionHref(question)}
                  prefetch={false}
                  className="flex h-full min-h-11 flex-col justify-center gap-2.5 rounded-sm text-sm leading-[1.7] text-primary hover:text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:justify-start lg:rounded-lg lg:border lg:border-border lg:bg-background lg:p-4 lg:text-[15px] lg:font-semibold lg:text-foreground lg:hover:border-input"
                >
                  <span className="break-words">{question.title}</span>
                  <span className="hidden text-caption font-normal text-muted-foreground lg:inline">{lineFacts(question)}</span>
                </Link>
              </li>
            ))}
          </ul>
          <Link
            href={answersSection.href}
            className="flex min-h-11 items-center self-start rounded-sm text-sm font-medium text-primary hover:text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:text-[15px]"
          >
            {words.showAll}
          </Link>
        </div>
      ) : null}
    </section>
  );
}
