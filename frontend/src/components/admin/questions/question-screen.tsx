"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Select } from "@/components/ui/select";
import { questionsApi, type Question } from "@/lib/api/admin-questions";
import { since } from "@/lib/formatters/since";
import { fieldsOf, inputOf, storedOf } from "@/lib/questions/desk";
import { DraftSaver, emptyAnswer, type DraftState } from "@/lib/questions/draft";
import { wayOf } from "@/lib/questions/inbox";
import { strings } from "@/lib/strings";
import { ActionsMenu } from "../actions-menu";
import { useAskAttention } from "../attention";
import { Notice, type NoticeValue } from "../notice";
import { useNow } from "../use-now";
import { CloseDialog } from "./close-dialog";
import { DeleteDialog } from "./delete-dialog";
import { DraftForm } from "./draft-form";
import { NextQuestion } from "./next-question";
import { SentAnswer } from "./sent-answer";

const words = strings.desk;

type Category = { id: string; name: string };

/**
 * One question and its answer (Admin artboard; D13, D15). The browser can show an old copy of the page after «رجوع», and
 * an old version would look like another admin's change, so the question is read once more when the page opens.
 */
export function QuestionScreen({ initial, categories, telegram }: { initial: Question; categories: Category[]; telegram: boolean }) {
  const [{ round, question }, setDesk] = React.useState({ round: 0, question: initial });
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const [deleted, setDeleted] = React.useState(false);
  const begin = React.useCallback((next: Question) => setDesk((desk) => ({ round: desk.round + 1, question: next })), []);
  const touched = React.useRef(false);

  React.useEffect(() => {
    void questionsApi.read(initial.id).then(
      (now) => {
        if (now.version !== initial.version && !touched.current) begin(now);
      },
      // The page has what the server gave it a moment ago.
      () => undefined,
    );
  }, [initial, begin]);

  if (deleted) return <Deleted />;
  return (
    <>
      <Notice value={notice} className="mt-4" />
      <Desk
        key={round}
        initial={question}
        categories={categories}
        telegram={telegram}
        onTouch={() => (touched.current = true)}
        onNotice={setNotice}
        onBegin={begin}
        onDeleted={() => setDeleted(true)}
      />
    </>
  );
}

/** In the place of a question that is gone, with the way on. */
function Deleted() {
  const said = React.useRef<HTMLParagraphElement>(null);
  React.useEffect(() => said.current?.focus(), []);
  return (
    <div className="mt-4 flex flex-col gap-3.5 rounded-lg border border-border bg-card p-3.5">
      <p ref={said} tabIndex={-1} data-testid="deleted" className="text-[15px] font-semibold text-heading focus:outline-none">
        {words.removed}
      </p>
      <NextQuestion />
    </div>
  );
}

/** The question from one beginning on, with the one saver through which all its changes go. */
function Desk({
  initial,
  categories,
  telegram,
  onTouch,
  onNotice,
  onBegin,
  onDeleted,
}: {
  initial: Question;
  categories: Category[];
  telegram: boolean;
  onTouch: () => void;
  onNotice: (notice: NoticeValue) => void;
  /** Goes on with the question as it is now, and forgets what is written here. */
  onBegin: (question: Question) => void;
  onDeleted: () => void;
}) {
  const router = useRouter();
  const now = useNow(30_000);
  const askAttention = useAskAttention();
  const [question, setQuestion] = React.useState(initial);
  const [fields, setFields] = React.useState(() => fieldsOf(initial.answer));
  const [saving, setSaving] = React.useState<{ state: DraftState; error?: unknown }>({ state: "same" });
  const [asking, setAsking] = React.useState<"close" | "discard" | "delete" | null>(null);
  /** A recording that the draft does not have yet. */
  const [recording, setRecording] = React.useState(false);
  /** How often the draft was thrown away: a recording on its way goes with it. */
  const [thrownAway, setThrownAway] = React.useState(0);
  const { setDirty, dialog } = useLeaveGuard(recording ? words.recorder.leave : words.leave, { links: true });

  const { id } = initial;
  const [saver] = React.useState(() => {
    const keep = (after: Question) => {
      setQuestion(after);
      return storedOf(after);
    };
    return new DraftSaver(storedOf(initial), {
      save: async (answer, version, closing) => keep(await questionsApi.saveDraft(id, version, answer, closing)),
      read: async () => storedOf(await questionsApi.read(id)),
      after(ms, run) {
        const timer = window.setTimeout(run, ms);
        return () => window.clearTimeout(timer);
      },
      onState: (state, error) => setSaving({ state, error }),
    });
  });

  // What waits for its two seconds is saved when the page is hidden, closed or left.
  React.useEffect(() => {
    const save = () => {
      if (document.visibilityState === "hidden") saver.flush();
    };
    const leave = () => saver.flush();
    document.addEventListener("visibilitychange", save);
    window.addEventListener("pagehide", leave);
    return () => {
      document.removeEventListener("visibilitychange", save);
      window.removeEventListener("pagehide", leave);
      saver.flush();
    };
  }, [saver]);

  const open = question.status === "received" || question.status === "in_progress";
  // A draft that cannot be saved is lost with the page, and so is a recording that has not arrived.
  const unsaved = open && (recording || ["failed", "refused", "conflict"].includes(saving.state));
  React.useEffect(() => setDirty(unsaved), [unsaved, setDirty]);

  /** Every other change of the question, in its turn. */
  const change = async (run: (version: number) => Promise<Question>): Promise<Question> => {
    let after = question;
    await saver.inTurn(async (version) => {
      after = await run(version);
      return storedOf(after);
    });
    setQuestion(after);
    return after;
  };

  const chooseCategory = async (category: string | null) => {
    onTouch();
    onNotice(null);
    try {
      await change((version) => questionsApi.setCategory(id, version, category));
      onNotice({ ok: words.categorySaved });
    } catch (error) {
      onNotice({ error });
    }
  };

  const { drafting, close_reason: reason } = question;
  return (
    <article aria-label={words.title(question.code)} data-testid="question" data-status={question.status} className="mt-4 flex flex-col gap-3.5 rounded-lg border border-border bg-card p-3.5">
      <header className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col text-xs leading-[1.8] text-muted-foreground">
          {now === null ? <span aria-hidden>&nbsp;</span> : <span>{since(new Date(question.received_at), now)}</span>}
          <span>{wayOf(question)}</span>
        </div>
        <div className="flex items-center gap-1">
          <Select
            controlSize="sm"
            aria-label={words.category}
            value={question.category?.id ?? ""}
            onChange={(event) => void chooseCategory(event.target.value || null)}
            className="max-w-[170px]"
          >
            <option value="">{words.noCategory}</option>
            {categories.map((category) => (
              <option key={category.id} value={category.id}>
                {category.name}
              </option>
            ))}
          </Select>
          <ActionsMenu
            label={words.more}
            actions={[
              ...(open ? [{ label: words.close, onChoose: () => setAsking("close") }] : []),
              ...(open && question.answer ? [{ label: words.discard, destructive: true, onChoose: () => setAsking("discard") }] : []),
              { label: words.remove, destructive: true, onChoose: () => setAsking("delete") },
            ]}
          />
        </div>
      </header>

      <div>
        <p dir="auto" data-testid="question-text" className="whitespace-pre-line break-words text-base font-semibold leading-[1.75] text-heading">
          {question.question}
        </p>
        {question.name ? <p className="mt-1 text-small text-muted-foreground">{words.asker(question.name)}</p> : null}
      </div>

      {open ? (
        <>
          {drafting && !drafting.self && now ? (
            <p data-testid="other-admin" className="rounded-md bg-sh-navy-50 px-3 py-2 text-small text-sh-navy-700 dark:bg-secondary dark:text-primary">
              {words.began(drafting.name, since(new Date(drafting.since), now))}
            </p>
          ) : null}
          <DraftForm
            key={thrownAway}
            question={question}
            telegram={telegram}
            fields={fields}
            saving={saving}
            saver={saver}
            onFields={(next) => {
              onTouch();
              onNotice(null);
              setFields(next);
              saver.change(inputOf(next));
            }}
            onPending={setRecording}
            onSent={(after) => {
              onNotice(null);
              setQuestion(after);
              setFields(fieldsOf(after.answer));
              askAttention();
              router.refresh();
            }}
            onTake={onBegin}
            onKeep={(theirs) => {
              setQuestion(theirs);
              saver.take(storedOf(theirs));
              saver.change(inputOf(fields));
            }}
          />
        </>
      ) : null}

      {question.status === "answered" && question.answer ? (
        <SentAnswer
          question={question}
          answer={question.answer}
          categories={categories}
          now={now}
          justSent={initial.status !== "answered"}
          change={change}
          onNews={setQuestion}
          onNotice={onNotice}
          onDirty={setDirty}
          onBegin={onBegin}
        />
      ) : null}

      {question.status === "closed" && reason ? (
        <div className="flex flex-col items-start gap-2.5 rounded-[10px] bg-background p-3.5">
          <p className="text-small">{words.closed(strings.inbox.closing.reasons[reason])}</p>
          {question.personal_deleted ? null : (
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={async () => {
                try {
                  onBegin(await change((version) => questionsApi.reopen(id, version)));
                  onNotice({ ok: words.reopened });
                  askAttention();
                } catch (error) {
                  onNotice({ error });
                }
              }}
            >
              {words.reopen}
            </Button>
          )}
        </div>
      ) : null}

      <CloseDialog
        questions={[question]}
        open={asking === "close"}
        onOpenChange={(next) => setAsking(next ? "close" : null)}
        // No draft may come after it, so it is the last thing the saver does.
        close={async (why) => {
          let after = question;
          await saver.finish(async (version) => {
            await questionsApi.close([{ id, version }], why);
            after = await questionsApi.read(id);
            return storedOf(after);
          });
          onBegin(after);
        }}
        onClosed={(said) => {
          onNotice({ ok: said });
          askAttention();
          router.refresh();
        }}
      />
      <ConfirmDialog
        open={asking === "discard"}
        onOpenChange={(next) => setAsking(next ? "discard" : null)}
        title={words.discardAsk.title}
        body={words.discardAsk.body}
        confirmLabel={words.discardAsk.confirm}
        cancelLabel={strings.content.cancel}
        onConfirm={() => {
          setAsking(null);
          setFields(fieldsOf(null));
          setThrownAway((times) => times + 1);
          saver.change(emptyAnswer);
          saver.flush();
          onNotice({ ok: words.discarded });
        }}
        testID="discard-draft"
      />
      <DeleteDialog
        open={asking === "delete"}
        onOpenChange={(next) => setAsking(next ? "delete" : null)}
        // As with closing: no draft may come after it.
        onDelete={async () => {
          await saver.finish(async (version) => {
            await questionsApi.remove(id, version);
            return storedOf(question);
          });
          askAttention();
          onDeleted();
        }}
      />
      {dialog}
    </article>
  );
}
