import type { AnswerInput } from "../api/admin-questions";
import { ProblemError } from "../api/problem";
import { plainText } from "./form";

/** How long after the last change a draft is saved (`contracts/ui-routes.md`). */
const SAVE_AFTER_MS = 2_000;
/** How long after a try without an answer it is tried again. */
const AGAIN_AFTER_MS = 10_000;

/** An answer as the server has it. */
export type StoredDraft = { version: number; answer: AnswerInput };

/**
 * `waiting`: changed, and saved soon. `failed`: tried again by itself. `refused`: the server does not take it as it is.
 * `conflict`: another admin changed, sent or closed it, and nothing is saved until this one has looked.
 */
export type DraftState = "same" | "waiting" | "saving" | "saved" | "failed" | "refused" | "conflict";

export const emptyAnswer: AnswerInput = { text: "", voice_id: null, item_id: null, item_at_sec: null, visibility: "private" };

/** Whether nobody has written, recorded or linked anything. The visibility alone is no answer. */
export function isEmpty({ text, voice_id, item_id }: AnswerInput): boolean {
  return plainText(text) === "" && voice_id === null && item_id === null;
}

export function sameAnswer(a: AnswerInput, b: AnswerInput): boolean {
  if (isEmpty(a) && isEmpty(b)) return true;
  return (
    plainText(a.text) === plainText(b.text) &&
    a.voice_id === b.voice_id &&
    a.item_id === b.item_id &&
    a.item_at_sec === b.item_at_sec &&
    a.visibility === b.visibility
  );
}

/** Whether the question is another one than this page thinks. */
export function isOvertaken(error: unknown): boolean {
  return error instanceof ProblemError && ["EDIT_CONFLICT", "UNSUPPORTED_STATE_TRANSITION"].includes(error.problem.code);
}

/** Whether nobody can say what the server did: no answer, or one that is about the server itself. */
export function isUnclear(error: unknown): boolean {
  return !(error instanceof ProblemError) || error.problem.status >= 500 || error.problem.status === 429;
}

/**
 * Calls `save` as soon as the page is hidden, closed or left, and answers how to stop that. A browser waits only a moment
 * for `pagehide` when a tab closes, and a busy page misses it. It asks the page before that, with `beforeunload`.
 */
export function whenLeft(page: EventTarget, shown: EventTarget & { visibilityState: string }, save: () => void): () => void {
  const hidden = () => {
    if (shown.visibilityState === "hidden") save();
  };
  shown.addEventListener("visibilitychange", hidden);
  page.addEventListener("beforeunload", save);
  page.addEventListener("pagehide", save);
  return () => {
    shown.removeEventListener("visibilitychange", hidden);
    page.removeEventListener("beforeunload", save);
    page.removeEventListener("pagehide", save);
  };
}

type Work = {
  /** The page may be gone before the answer comes, at every saving: the request has to outlive it. */
  save: (answer: AnswerInput, version: number) => Promise<StoredDraft>;
  read: () => Promise<StoredDraft>;
  /** A timer; answers how to stop it. */
  after: (ms: number, run: () => void) => () => void;
  onState: (state: DraftState, error?: unknown) => void;
};

/**
 * Keeps an answer on the server while it is written (FR-013). Everything that changes the question goes through here in
 * turn, because each change needs the version that the one before it left.
 */
export class DraftSaver {
  private wanted: AnswerInput;
  private state: DraftState = "same";
  private stopTimer: (() => void) | null = null;
  private last: Promise<unknown> = Promise.resolve();
  /** What was sent when no answer came: the server may have it. */
  private unsure: AnswerInput | null = null;
  private finished = false;

  constructor(
    private stored: StoredDraft,
    private readonly work: Work,
  ) {
    this.wanted = stored.answer;
  }

  /** The answer as the page has it now. */
  change(answer: AnswerInput): void {
    this.wanted = answer;
    if (this.finished || this.state === "conflict" || this.state === "saving") return;
    this.plan(SAVE_AFTER_MS);
  }

  /** Saves at once what waits, because the page is hidden or left; what was written during a saving goes right after it. */
  flush(): void {
    if (this.stopTimer || this.state === "saving") void this.save();
  }

  /** The question as another admin left it. What is written here stays until `change` says otherwise. */
  take(stored: StoredDraft): void {
    this.stored = stored;
    this.unsure = null;
    this.tell("same");
  }

  /** Runs another change of the question when it is its turn. */
  inTurn<T extends StoredDraft>(run: (version: number) => Promise<T>): Promise<T> {
    const turn = this.last.then(async () => {
      if (this.unsure) await this.catchUp(this.unsure);
      const after = await run(this.stored.version);
      this.stored = { ...this.stored, version: after.version };
      return after;
    });
    this.last = turn.catch(() => undefined);
    return turn;
  }

  /** Sends the answer. From here on no draft is saved any more, unless the sending fails. */
  async finish<T extends StoredDraft>(run: (version: number) => Promise<T>): Promise<T> {
    this.finished = true;
    this.clearTimer();
    try {
      return await this.inTurn(run);
    } catch (error) {
      this.finished = false;
      if (isOvertaken(error)) this.tell("conflict", error);
      else this.plan(SAVE_AFTER_MS);
      throw error;
    }
  }

  private save(): Promise<unknown> {
    this.clearTimer();
    const turn = this.last.then(async () => {
      if (this.finished || this.state === "conflict") return;
      this.clearTimer();
      const answer = this.wanted;
      this.tell("saving");
      try {
        if (this.unsure) await this.catchUp(this.unsure);
        if (!sameAnswer(answer, this.stored.answer)) {
          const { version } = await this.work.save(answer, this.stored.version);
          this.stored = { version, answer };
        }
        this.tell("saved");
        // What was written meanwhile.
        if (!this.finished && !sameAnswer(this.wanted, answer)) this.plan(SAVE_AFTER_MS);
      } catch (error) {
        if (isOvertaken(error)) this.tell("conflict", error);
        else if (isUnclear(error)) {
          this.unsure = answer;
          this.tell("failed", error);
          if (!this.finished) this.startTimer(AGAIN_AFTER_MS);
        } else this.tell("refused", error);
      }
    });
    this.last = turn;
    return turn;
  }

  /** After a lost answer: a server that has exactly what was sent took it from here. */
  private async catchUp(sent: AnswerInput): Promise<void> {
    const found = await this.work.read();
    if (found.version !== this.stored.version && !sameAnswer(found.answer, sent)) {
      throw new ProblemError({ type: "", title: "", status: 409, code: "EDIT_CONFLICT" });
    }
    this.stored = found;
    this.unsure = null;
  }

  private plan(ms: number): void {
    this.clearTimer();
    if (this.unsure === null && sameAnswer(this.wanted, this.stored.answer)) {
      if (this.state !== "saved") this.tell("same");
      return;
    }
    this.tell("waiting");
    this.startTimer(ms);
  }

  private startTimer(ms: number): void {
    this.clearTimer();
    this.stopTimer = this.work.after(ms, () => void this.save());
  }

  private clearTimer(): void {
    this.stopTimer?.();
    this.stopTimer = null;
  }

  private tell(state: DraftState, error?: unknown): void {
    if (state === this.state && error === undefined) return;
    this.state = state;
    this.work.onState(state, error);
  }
}
