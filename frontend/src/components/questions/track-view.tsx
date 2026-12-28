"use client";

import * as React from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { CheckCircle2, SearchX, Send } from "lucide-react";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { LoadingState } from "@/components/common/loading-state";
import { AnswerCard } from "@/components/questions/answer-card";
import { TrackCode } from "@/components/questions/track-code";
import { TrackSteps } from "@/components/questions/track-steps";
import { useTracked } from "@/components/questions/use-tracked";
import { useSite } from "@/components/site-provider";
import { Button } from "@/components/ui/button";
import { readRecording, type Tracked } from "@/lib/api/questions";
import { answerSentence, arrivedWith, dayOf } from "@/lib/questions/track";
import { strings } from "@/lib/strings";

const words = strings.public.track;

/** What a private link shows, as the browser asked for it (Track artboard; D2, D6 to D8). */
export function TrackView() {
  const token = useParams<{ token: string }>()?.token;
  const { found, retry, watch } = useTracked(token);
  const recording = React.useCallback((signal: AbortSignal) => readRecording(token ?? "", signal), [token]);

  if (found === "loading") return <LoadingState label={words.loading} />;
  if (found === "failed") {
    return <ErrorState title={strings.content.errors.connection} retryLabel={strings.public.player.retry} onRetry={retry} />;
  }
  if (found === "unknown") return <Unknown />;
  return <Question question={found} recording={recording} onConnect={watch} />;
}

function Unknown() {
  return (
    <EmptyState
      icon={<SearchX strokeWidth={1.75} aria-hidden />}
      title={words.unknown}
      headingLevel={2}
      testID="unknown-link"
      action={
        <Button asChild variant="secondary" size="sm">
          <Link href="/ask">{strings.layout.askSheikh}</Link>
        </Button>
      }
    />
  );
}

function Question({
  question,
  recording,
  onConnect,
}: {
  question: Tracked;
  recording: (signal: AbortSignal) => Promise<Blob>;
  onConnect: () => void;
}) {
  const now = new Date();
  const { answer } = question;
  const arrived = arrivedWith(window.location.hash, question, now);
  const sentence = answerSentence(question);
  return (
    <>
      {arrived ? (
        <Good>
          <span>
            <span className="font-semibold">{words.arrived}</span>
            {arrived.left ? <span className="block text-sm">{words.left(arrived.left)}</span> : null}
          </span>
        </Good>
      ) : null}
      <TrackCode code={question.code} />
      <Telegram question={question} onConnect={onConnect} />
      <TrackSteps status={question.status} />
      <section>
        <Heading>{words.question(dayOf(question.received_at, now))}</Heading>
        <p className="whitespace-pre-line break-words rounded-lg border border-border bg-card p-3.5 text-base leading-[1.85]" data-testid="asked">
          {question.question}
        </p>
      </section>
      <section>
        {answer ? <Heading>{words.answer(dayOf(answer.answered_at, now))}</Heading> : null}
        <p role="status" className="mb-2 text-sm leading-[1.75] text-nav-muted empty:hidden" data-testid="answer-state">
          {sentence}
        </p>
        {answer ? (
          // Another recording after a correction is another sound.
          <AnswerCard
            key={answer.edited_at ?? answer.answered_at}
            voice={answer.voice && { file: recording, duration: answer.voice.duration_sec }}
            text={answer.text}
            lesson={answer.lesson}
          >
            {answer.lesson_gone ? <p className="text-sm text-muted-foreground">{words.lessonGone}</p> : null}
            {answer.edited_at ? <p className="text-xs text-muted-foreground">{words.edited(dayOf(answer.edited_at, now))}</p> : null}
          </AnswerCard>
        ) : null}
      </section>
    </>
  );
}

function Heading({ children }: { children: React.ReactNode }) {
  return <h2 className="mb-1.5 font-body text-[13px] font-semibold text-nav-muted">{children}</h2>;
}

/** Something that went well, in the green box of the artboard. */
function Good({ children }: { children: React.ReactNode }) {
  return (
    <div
      role="status"
      className="flex items-center gap-2.5 rounded-lg border border-sh-success/25 bg-badge-completed px-3.5 py-2.5 text-[15px] text-badge-completed-foreground"
    >
      <CheckCircle2 className="size-5 shrink-0" strokeWidth={1.75} aria-hidden />
      {children}
    </div>
  );
}

/** The bot: whether it is connected, or the button that opens it (D6). Nothing when the answer comes by email anyway. */
function Telegram({ question: { telegram, delivery }, onConnect }: { question: Tracked; onConnect: () => void }) {
  const site = useSite();
  if (telegram?.linked) {
    // It would not be true beside "it could not be delivered", or when the answer went by email.
    if (delivery && (delivery.state === "failed" || delivery.channel === "email")) return null;
    return <Good>{words.connected(strings.public.about.bot(site.sheikhShortName))}</Good>;
  }
  if (!telegram?.url) return null;
  return (
    <section className="flex flex-col items-center gap-1.5 rounded-lg border border-border bg-card p-3.5 text-center" data-testid="connect">
      <Button asChild size="sm" className="w-full lg:w-auto lg:px-8">
        <a href={telegram.url} target="_blank" rel="noopener noreferrer" onClick={onConnect}>
          <Send strokeWidth={1.75} aria-hidden />
          {words.connect}
        </a>
      </Button>
      <p className="text-[13px] text-nav-muted">{words.connectHint}</p>
    </section>
  );
}
