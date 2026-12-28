"use client";

import * as React from "react";
import { similarQuestions, type SimilarQuestion } from "@/lib/api/questions";
import { questionHref } from "@/lib/public-links";
import { similarText } from "@/lib/questions/form";
import { strings } from "@/lib/strings";

/** How long after the last key the similar questions are looked for. */
const PAUSE_MS = 600;

/** The published questions like the one that is being typed. Whatever goes wrong shows nothing (FR-005). */
function useSimilar(body: string): SimilarQuestion[] {
  const text = similarText(body);
  const [found, setFound] = React.useState<SimilarQuestion[]>([]);
  React.useEffect(() => {
    if (text === null) {
      setFound([]);
      return;
    }
    let over = false;
    const show = (questions: SimilarQuestion[]) => {
      if (!over) setFound(questions);
    };
    const pause = setTimeout(() => void similarQuestions(text).then(show, () => show([])), PAUSE_MS);
    return () => {
      over = true;
      clearTimeout(pause);
    };
  }, [text]);
  return found;
}

/** «أسئلة شبه سؤالك اتجاوب عليها» (Ask artboard). Each opens in a new tab, so what was typed is not lost. */
export function SimilarQuestions({ body }: { body: string }) {
  const questions = useSimilar(body);
  return (
    // The heading is read out when it appears; the questions wait to be read.
    <div className={questions.length > 0 ? "rounded-lg border border-border bg-card px-3.5 py-3" : "-mt-4"} data-testid="similar-questions">
      <p role="status" className="text-[13px] font-semibold text-nav-muted">
        {questions.length > 0 ? strings.public.ask.similar : null}
      </p>
      {questions.length > 0 ? (
        <ul className="mt-1">
          {questions.map((question) => (
            <li key={question.number}>
              <a
                href={questionHref(question)}
                target="_blank"
                rel="noopener"
                className="flex min-h-11 items-center break-words text-sm text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                {question.title}
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
