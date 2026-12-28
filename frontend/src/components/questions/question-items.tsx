"use client";

import * as React from "react";
import Link from "next/link";
import { ChevronDown } from "lucide-react";
import { AnswerParts } from "@/components/questions/answer-card";
import { QuestionBody, QuestionFacts } from "@/components/questions/question-facts";
import type { PublicQuestion } from "@/lib/api/public-types";
import { questionHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * Published questions, one of them open, at first the first (QA artboard). The title leads to the question's own page;
 * a press anywhere else on its line opens and closes it. A recording that plays stops with its item.
 */
export function QuestionItems({ questions, today }: { questions: PublicQuestion[]; today: string }) {
  const [open, setOpen] = React.useState<number | undefined>(questions[0]?.number);
  return (
    <ul className="mt-3 flex flex-col gap-2.5">
      {questions.map((question) => (
        <Item
          key={question.number}
          question={question}
          today={today}
          open={question.number === open}
          onToggle={() => setOpen(question.number === open ? undefined : question.number)}
        />
      ))}
    </ul>
  );
}

function Item({ question, today, open, onToggle }: { question: PublicQuestion; today: string; open: boolean; onToggle: () => void }) {
  const { number, title, body, answer } = question;
  const answerID = `answer-${number}`;
  return (
    <li className="rounded-lg border border-border bg-card" data-testid="question">
      <div className="relative flex items-start gap-2.5 p-3.5">
        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          <h2 className="font-body text-[15px] font-semibold leading-[1.6]">
            <Link
              href={questionHref(question)}
              prefetch={false}
              className="relative z-10 break-words rounded-sm hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              {title}
            </Link>
          </h2>
          <QuestionFacts question={question} today={today} />
        </div>
        <button
          type="button"
          aria-label={strings.public.answers.answerTo(title)}
          aria-expanded={open}
          aria-controls={open ? answerID : undefined}
          onClick={onToggle}
          className="-me-2.5 -mt-2.5 flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground after:absolute after:inset-0 after:rounded-lg focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-inset focus-visible:after:ring-ring no-js:hidden"
        >
          <ChevronDown
            className={cn("size-5 transition-transform duration-base ease-out-soft motion-reduce:transition-none", open && "rotate-180")}
            strokeWidth={1.75}
            aria-hidden
          />
        </button>
      </div>
      {open ? (
        <div id={answerID} className="flex flex-col gap-3 border-t border-table-line p-3.5" data-testid="answer">
          <QuestionBody body={body} />
          <AnswerParts voice={answer.voice && { file: answer.voice.url, duration: answer.voice.duration_sec }} text={answer.text} lesson={answer.lesson} />
        </div>
      ) : null}
    </li>
  );
}
