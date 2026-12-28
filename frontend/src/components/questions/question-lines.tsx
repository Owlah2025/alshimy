import { LinkLines, type LinkLine } from "@/components/public/link-lines";
import type { QuestionLine } from "@/lib/api/public-types";
import { questionHref } from "@/lib/public-links";
import { lineFacts } from "@/lib/questions/published";

/** «فقه · رد صوتي» under the title. */
export function questionLine(question: QuestionLine): LinkLine {
  return { id: question.number, title: question.title, href: questionHref(question), facts: [lineFacts(question)] };
}

export function QuestionLines({ questions }: { questions: QuestionLine[] }) {
  return <LinkLines lines={questions.map(questionLine)} />;
}
