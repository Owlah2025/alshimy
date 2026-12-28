"use client";

import { questionsApi, type StoredAnswer } from "@/lib/api/admin-questions";
import { lessonLink } from "@/lib/questions/track";
import { strings } from "@/lib/strings";
import { RecordingRow } from "./recording-row";

const words = strings.desk;

/** The answer that the server has for a question: its text, its recording and its lesson, whichever there are. */
export function AnswerView({ questionID, answer }: { questionID: string; answer: StoredAnswer }) {
  const { text, voice, lesson } = answer;
  return (
    <div className="flex flex-col gap-2" data-testid="answer-view">
      {text ? (
        <p dir="auto" className="whitespace-pre-line break-words text-[15px] leading-[1.8]">
          {text}
        </p>
      ) : null}
      {voice ? <RecordingRow key={voice.id} duration={voice.duration_sec} fetchFile={(signal) => questionsApi.recording(questionID, signal)} /> : null}
      {lesson ? (
        <div className="rounded-md bg-sh-navy-50 px-3 py-2 text-[13px] text-sh-navy-700 dark:bg-secondary dark:text-primary">
          <p className="font-semibold">{lesson.title}</p>
          <p>{lessonLink(lesson).facts}</p>
          {lesson.public ? null : <p className="mt-1 text-muted-foreground">{words.lessonHidden}</p>}
        </div>
      ) : null}
    </div>
  );
}
