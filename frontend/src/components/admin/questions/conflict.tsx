"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { adminMessage } from "@/lib/admin/messages";
import { questionsApi, type Question } from "@/lib/api/admin-questions";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";
import { AnswerView } from "./answer-view";

const words = strings.desk;

/**
 * Another admin changed the question while this one wrote (FR-027). Nothing is saved and nothing is thrown away until
 * this one has seen what the other has, and says which of the two stays.
 */
export function Conflict({
  id,
  onTake,
  mayKeep,
  onKeep,
}: {
  id: string;
  /** Theirs instead of what is written here. */
  onTake: (theirs: Question) => void;
  /** Whether what is written here can still take the place of theirs. */
  mayKeep: (theirs: Question) => boolean;
  onKeep: (theirs: Question) => void;
}) {
  const [theirs, setTheirs] = React.useState<Question | null>(null);
  const { busy, error, run } = useAction();
  return (
    <div role="alert" data-testid="conflict" className="flex flex-col gap-2.5 rounded-[10px] border border-destructive/30 bg-destructive/10 p-3.5">
      <p className="text-small font-semibold text-destructive">{words.conflict}</p>
      {theirs === null ? (
        <>
          <Button type="button" variant="secondary" size="sm" className="self-start" disabled={busy} onClick={() => void run(async () => setTheirs(await questionsApi.read(id)))}>
            {words.showTheirs}
          </Button>
          {error ? <p className="text-small text-destructive">{adminMessage(error)}</p> : null}
        </>
      ) : (
        <>
          <section aria-label={words.theirs} className="rounded-md bg-card p-3">
            {theirs.status === "closed" ? (
              <p className="text-small">{words.theirsClosed}</p>
            ) : theirs.answer ? (
              <AnswerView questionID={id} answer={theirs.answer} />
            ) : (
              <p className="text-small text-muted-foreground">{words.theirsEmpty}</p>
            )}
          </section>
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => onTake(theirs)}>
              {words.takeTheirs}
            </Button>
            {mayKeep(theirs) ? (
              <Button type="button" size="sm" onClick={() => onKeep(theirs)}>
                {words.keepMine}
              </Button>
            ) : null}
          </div>
        </>
      )}
    </div>
  );
}
