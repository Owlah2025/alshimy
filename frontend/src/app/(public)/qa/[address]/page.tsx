import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { BackHeader } from "@/components/public/back-header";
import { Breadcrumb } from "@/components/public/breadcrumb";
import { JsonLd } from "@/components/public/json-ld";
import { PageMain } from "@/components/public/page-main";
import { AnswerCard } from "@/components/questions/answer-card";
import { QuestionBody, QuestionFacts } from "@/components/questions/question-facts";
import { QuestionLines } from "@/components/questions/question-lines";
import { Button } from "@/components/ui/button";
import { readQuestion } from "@/lib/api/public";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { questionHref } from "@/lib/public-links";
import { aboutQuestion, questionAddress } from "@/lib/questions/published";
import { breadcrumbData } from "@/lib/seo/json-ld";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

type Props = { params: Promise<{ address: string }> };

const words = strings.public.answers;
const { home, qa } = strings.layout.items;

/** The question of an address. The number finds it; other words lead to the address with those of its title now. */
async function questionOf({ params }: Props) {
  const address = questionAddress((await params).address) ?? notFound();
  const question = await readQuestion(address.number);
  // For now only: a title can become again what it was, and a browser keeps a permanent one.
  if (address.words !== question.slug) redirect(questionHref(question));
  return question;
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  const [question, site] = await Promise.all([questionOf(props), getSite()]);
  return pageMetadata(site, { title: question.title, path: questionHref(question), description: aboutQuestion(question) });
}

/** `/qa/{number}-{title}`: a published question with its answer (spec 006, FR-035; D9). */
export default async function QuestionPage(props: Props) {
  const question = await questionOf(props);
  const { title, body, answer, related } = question;
  const steps = [
    { name: home, path: "/" },
    { name: qa, path: "/qa" },
  ];
  return (
    <>
      <JsonLd things={[breadcrumbData([...steps, { name: title, path: questionHref(question) }])]} />
      <BackHeader href="/qa" label={words.back} name={qa} />
      <PageMain className="flex flex-col gap-5 lg:max-w-[768px]">
        <div className="flex flex-col gap-2.5">
          <Breadcrumb steps={steps} current={title} />
          <h1 className="break-words text-h2 text-heading lg:text-h1">{title}</h1>
          <QuestionFacts question={question} today={todayInCairo()} />
          <QuestionBody body={body} />
        </div>
        <section>
          <h2 className="mb-1.5 font-body text-[13px] font-semibold text-nav-muted">{words.answer}</h2>
          <AnswerCard
            voice={answer.voice && { file: answer.voice.url, duration: answer.voice.duration_sec }}
            text={answer.text}
            lesson={answer.lesson}
          />
        </section>
        {related.length > 0 ? (
          <section>
            <h2 className="mb-2 font-body text-sm font-semibold text-muted-foreground">{words.related}</h2>
            <QuestionLines questions={related} />
          </section>
        ) : null}
        <Button asChild className="self-start">
          <Link href="/ask">{strings.layout.askSheikh}</Link>
        </Button>
      </PageMain>
    </>
  );
}
