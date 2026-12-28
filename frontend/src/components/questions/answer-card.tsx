import Link from "next/link";
import { PlayIcon } from "@/components/player/icons";
import { AnswerPlayer, type Recording } from "@/components/questions/answer-player";
import type { LinkedLesson } from "@/lib/api/public-types";
import { lessonLink } from "@/lib/questions/track";
import { cn } from "@/lib/utils";

type Parts = { voice: { file: Recording; duration: number } | null; text: string | null; lesson: LinkedLesson | null };

/** What the sheikh answered: his recording, his text and the lesson he points to, whichever there are, in this order. */
export function AnswerParts({ voice, text, lesson }: Parts) {
  const link = lesson && lessonLink(lesson);
  return (
    <>
      {voice ? <AnswerPlayer duration={voice.duration} file={voice.file} /> : null}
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
    </>
  );
}

/** An answer in the gold frame of the Track artboard. `children` is what else is said of it. */
export function AnswerCard({ children, className, ...parts }: Parts & { children?: React.ReactNode; className?: string }) {
  return (
    <div className={cn("flex flex-col gap-3 rounded-lg border border-sh-gold-500 bg-card p-3.5", className)} data-testid="answer">
      <AnswerParts {...parts} />
      {children}
    </div>
  );
}
