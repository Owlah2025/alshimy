"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { questionsApi, type Finding, type Publication, type Question } from "@/lib/api/admin-questions";
import { wordingOf, type WordingFields } from "@/lib/questions/publish";
import { dayOf } from "@/lib/questions/track";
import { strings } from "@/lib/strings";
import { useAskAttention } from "../attention";
import type { NoticeValue } from "../notice";
import { textButtonClass } from "../panel";
import { useAction } from "../use-action";
import { PublishForm } from "./publish-form";

const words = strings.desk.publish;

export type Change = (run: (version: number) => Promise<Question>) => Promise<Question>;

/** What an admin has written here and not published. */
export type Unpublished = { fields: WordingFields; reviewed: boolean; found: Finding[] };

export const unpublished = (question: Question): Unpublished => ({ fields: wordingOf(question), reviewed: false, found: [] });

/** «النشر» of a question whose answer may become public (D16). The answer stands above it on the same page. */
export function Publishing({
  question,
  categories,
  now,
  written,
  onWrite,
  change,
  onCorrect,
  onNotice,
  onDirty,
}: {
  question: Question;
  categories: { id: string; name: string }[];
  now: Date | null;
  written: Unpublished;
  onWrite: (written: Unpublished) => void;
  change: Change;
  onCorrect: () => void;
  onNotice: (notice: NoticeValue) => void;
  onDirty: (dirty: boolean) => void;
}) {
  const router = useRouter();
  const askAttention = useAskAttention();
  const heading = React.useRef<HTMLHeadingElement>(null);
  const [editing, setEditing] = React.useState(false);
  const { published, publication } = question;

  const done = (after: Question, said: string) => {
    setEditing(false);
    onWrite(unpublished(after));
    onNotice({ ok: said });
    askAttention();
    router.refresh();
    // The button that was pressed is gone.
    heading.current?.focus();
  };

  return (
    <section aria-labelledby={`${question.id}-publishing`} data-testid="publishing" className="flex flex-col gap-3 border-t border-table-line pt-3.5">
      <h2 id={`${question.id}-publishing`} ref={heading} tabIndex={-1} className="font-body text-[15px] font-semibold text-heading focus:outline-none">
        {words.heading}
      </h2>
      {published && publication && !editing ? (
        <OnTheSite
          publication={publication}
          now={now}
          onEdit={() => {
            onNotice(null);
            onWrite(unpublished(question));
            setEditing(true);
          }}
          onFirst={async (first) => done(await change((version) => questionsApi.putFirst(question.id, version, first)), first ? words.firstDone : words.notFirstDone)}
          onTakeBack={async () => done(await change((version) => questionsApi.takeBack(question.id, version)), words.takenBack)}
          onNotice={onNotice}
        />
      ) : (
        <>
          {!published && publication ? <p className="text-small text-muted-foreground">{words.wasPublished}</p> : null}
          <PublishForm
            question={question}
            categories={categories}
            written={written}
            onWrite={(next) => {
              onNotice(null);
              onWrite(next);
            }}
            change={change}
            onCorrect={onCorrect}
            onDirty={onDirty}
            onDone={(after) => done(after, published ? words.wordsSaved : words.done)}
            onCancel={
              published
                ? () => {
                    setEditing(false);
                    onWrite(unpublished(question));
                    heading.current?.focus();
                  }
                : null
            }
          />
        </>
      )}
    </section>
  );
}

/** A question that everybody can read. */
function OnTheSite({
  publication: { number, title, body, published_at: at, published_by: by, featured },
  now,
  onEdit,
  onFirst,
  onTakeBack,
  onNotice,
}: {
  publication: Publication;
  now: Date | null;
  onEdit: () => void;
  onFirst: (first: boolean) => Promise<void>;
  onTakeBack: () => Promise<void>;
  onNotice: (notice: NoticeValue) => void;
}) {
  const [asking, setAsking] = React.useState(false);
  const { busy, run } = useAction();
  const press = (action: () => Promise<void>) =>
    void run(async () => {
      setAsking(false);
      onNotice(null);
      try {
        await action();
      } catch (error) {
        onNotice({ error });
      }
    });
  return (
    <>
      <div className="flex flex-col gap-1">
        <p className="text-xs leading-[1.8] text-muted-foreground">
          {at === null ? null : words.live(by ?? "", dayOf(at, now ?? new Date(at)))}
          {featured ? <span className="font-semibold text-primary"> · {words.isFirst}</span> : null}
        </p>
        <p dir="auto" data-testid="public-title" className="break-words text-[15px] font-semibold leading-[1.75]">
          {title}
        </p>
        {body ? (
          <p dir="auto" className="whitespace-pre-line break-words text-[15px] leading-[1.8]">
            {body}
          </p>
        ) : null}
        {number === null ? null : (
          // The page leads to its whole address.
          <a href={`/qa/${number}`} target="_blank" rel="noopener" className={`${textButtonClass} self-start px-0`}>
            {words.open}
          </a>
        )}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="secondary" size="sm" disabled={busy} onClick={onEdit}>
          {words.edit}
        </Button>
        <Button type="button" variant="secondary" size="sm" disabled={busy} onClick={() => press(() => onFirst(!featured))}>
          {featured ? words.notFirst : words.first}
        </Button>
        <Button type="button" variant="destructive" size="sm" disabled={busy} onClick={() => setAsking(true)}>
          {words.takeBack}
        </Button>
      </div>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={words.takeBackAsk.title}
        body={words.takeBackAsk.body}
        confirmLabel={words.takeBackAsk.confirm}
        cancelLabel={strings.content.cancel}
        onConfirm={() => press(onTakeBack)}
        testID="take-back"
      />
    </>
  );
}
