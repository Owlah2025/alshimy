import type { StoredAnswer } from "@/lib/api/admin-questions";
import { formatDuration } from "@/lib/formatters/size";
import { lessonLink } from "@/lib/questions/track";
import { strings } from "@/lib/strings";

const words = strings.desk;

/** An answer to read: its text, its recording and its lesson, whichever there are. */
export function AnswerView({ answer }: { answer: StoredAnswer }) {
  const { text, voice, lesson } = answer;
  return (
    <div className="flex flex-col gap-2" data-testid="answer-view">
      {text ? (
        <p dir="auto" className="whitespace-pre-line break-words text-[15px] leading-[1.8]">
          {text}
        </p>
      ) : null}
      {voice ? <p className="rounded-md bg-background px-3 py-2 text-[13px]">{words.voice(formatDuration(voice.duration_sec))}</p> : null}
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
