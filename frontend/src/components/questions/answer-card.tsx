import Link from "next/link";
import { PlayIcon } from "@/components/player/icons";
import { AnswerPlayer } from "@/components/questions/answer-player";
import type { Tracked } from "@/lib/api/questions";
import { dayOf, lessonLink } from "@/lib/questions/track";
import { strings } from "@/lib/strings";

const words = strings.public.track;

/** What the sheikh answered: his recording, his text and the lesson he points to, whichever there are, in this order. */
export function AnswerCard({
  answer,
  fetchFile,
}: {
  answer: NonNullable<Tracked["answer"]>;
  fetchFile: (signal: AbortSignal) => Promise<Blob>;
}) {
  const { voice, text, lesson, lesson_gone, answered_at, edited_at } = answer;
  const link = lesson && lessonLink(lesson);
  return (
    <div className="flex flex-col gap-3 rounded-lg border border-sh-gold-500 bg-card p-3.5" data-testid="answer">
      {/* Another recording after a correction is another sound. */}
      {voice ? <AnswerPlayer key={edited_at ?? answered_at} duration={voice.duration_sec} fetchFile={fetchFile} /> : null}
      {text ? <p className="whitespace-pre-line break-words text-base leading-[1.85]">{text}</p> : null}
      {lesson && link ? (
        <Link
          href={link.href}
          prefetch={false}
          className="flex items-center gap-3 rounded-md bg-background px-3 py-2.5 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <span aria-hidden className="flex size-9 shrink-0 items-center justify-center rounded-sm bg-sh-navy-50 text-primary dark:bg-secondary">
            <PlayIcon size={16} />
          </span>
          <span className="flex min-w-0 flex-col">
            <span className="text-[15px] font-semibold">{lesson.title}</span>
            {link.facts ? <span className="text-xs text-muted-foreground">{link.facts}</span> : null}
          </span>
        </Link>
      ) : null}
      {lesson_gone ? <p className="text-sm text-muted-foreground">{words.lessonGone}</p> : null}
      {edited_at ? <p className="text-xs text-muted-foreground">{words.edited(dayOf(edited_at, new Date()))}</p> : null}
    </div>
  );
}
