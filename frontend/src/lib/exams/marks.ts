import type { WholeAttempt } from "../api/admin-attempts";
import { ProblemError } from "../api/problem";
import { isOvertaken, isUnclear } from "../questions/draft";
import { pointsToPass } from "./question-form";

/** How long after a press a mark is saved, and how long after the last letter of a comment. */
export const PRESSED_MS = 400;
export const TYPED_MS = 1_500;
/** How long after a try without an answer it is tried again. */
const AGAIN_MS = 10_000;

/** What an admin gives for one essay. */
export type Mark = { points: number | null; comment: string };
export type Marks = Readonly<Record<string, Mark>>;
/** `failed`: tried again by itself. `refused`: the server does not take it as it is. */
export type MarkState = "waiting" | "saved" | "failed" | "refused";

export const marksOf = ({ questions }: WholeAttempt): Marks =>
  Object.fromEntries(
    questions.filter(({ question }) => question.kind === "essay").map(({ question, points, comment }) => [question.id, { points, comment: comment ?? "" }]),
  );

const same = (a: Mark, b: Mark) => a.points === b.points && a.comment.trim() === b.comment.trim();

/** What the bar under the essays says. Its total is what is released (FR-039), its percentage is cut down like the server's. */
export function sumOf({ auto, total, pass_pct }: Pick<WholeAttempt, "auto" | "total" | "pass_pct">, marks: Marks) {
  const all = Object.values(marks);
  const points = (auto?.points ?? 0) + all.reduce((sum, mark) => sum + (mark.points ?? 0), 0);
  return {
    ready: all.every((mark) => mark.points !== null),
    points,
    percent: Math.floor((points * 100) / total),
    passed: points >= pointsToPass(pass_pct, total),
  };
}

export type MarksView = { whole: WholeAttempt; marks: Marks; states: Readonly<Record<string, MarkState>>; error: unknown };

type Work = {
  score: (version: number, question: string, mark: Mark) => Promise<WholeAttempt>;
  release: (version: number, total: number) => Promise<WholeAttempt>;
  read: () => Promise<WholeAttempt>;
  /** A timer; answers how to stop it. */
  after: (ms: number, run: () => void) => () => void;
  onView: (view: MarksView) => void;
  /** Another admin was faster, and the view has what is there now. */
  onOvertaken: (whole: WholeAttempt) => void;
};

/**
 * Keeps the marks of an attempt on the server while they are given (FR-038). They go one after the other, because each change
 * needs the version that the one before it left. What another admin gave meanwhile wins over what waits here for the same field.
 */
export class MarkKeeper {
  private view: MarksView;
  private stored: Marks;
  private stopTimer: (() => void) | null = null;
  private running: Promise<boolean> | null = null;
  /** No answer came to the last change: the server may have it. */
  private unsure: ((whole: WholeAttempt) => boolean) | null = null;

  constructor(
    whole: WholeAttempt,
    private readonly work: Work,
  ) {
    this.stored = marksOf(whole);
    this.view = { whole, marks: this.stored, states: {}, error: null };
  }

  current = (): MarksView => this.view;

  change(question: string, change: Partial<Mark>, ms: number): void {
    const { marks, states } = this.view;
    this.tell({ marks: { ...marks, [question]: { ...marks[question], ...change } }, states: { ...states, [question]: "waiting" } });
    this.plan(ms);
  }

  /** Saves at once what waits. False when something is not saved. */
  flush(): Promise<boolean> {
    this.stopTimer?.();
    this.stopTimer = null;
    this.running ??= this.save().finally(() => (this.running = null));
    return this.running;
  }

  /** The attempt as the server has it now, for a page that nobody has touched. */
  async refresh(): Promise<void> {
    const whole = await this.work.read();
    if (whole.version !== this.view.whole.version && this.open().length === 0) this.take(whole);
  }

  /** Releases exactly the total that the page shows, once everything is saved. True when the result is out. */
  async release(total: number): Promise<boolean> {
    const isOut = (whole: WholeAttempt) => whole.state === "graded" && whole.points === total;
    if (!(await this.flush())) return false;
    // No answer came to the last try, and a second release would look like another admin's.
    if (this.unsure && !(await this.catchUp())) return false;
    if (isOut(this.view.whole)) return true;
    try {
      this.take(await this.work.release(this.view.whole.version, total));
      return true;
    } catch (error) {
      if (isStale(error)) {
        await this.overtaken();
        return false;
      }
      if (!isUnclear(error)) throw error;
      this.unsure = isOut;
      const mine = await this.catchUp().catch(() => null);
      if (mine === false) return false;
      if (isOut(this.view.whole)) return true;
      throw error;
    }
  }

  /** The attempt after another change of it. */
  take(whole: WholeAttempt): void {
    this.unsure = null;
    this.stored = marksOf(whole);
    this.tell({ whole, marks: this.stored, states: {}, error: null });
  }

  /** The essays whose mark the server does not have, without those it refused as they are. */
  private open(): string[] {
    const { marks, states } = this.view;
    return Object.keys(marks).filter((question) => states[question] !== "refused" && !same(marks[question], this.stored[question]));
  }

  private async save(): Promise<boolean> {
    for (let question = this.open().at(0); question !== undefined; question = this.open().at(0)) {
      const sent = question;
      const mark = this.view.marks[sent];
      try {
        if (this.unsure && !(await this.catchUp())) continue;
        try {
          this.keep(await this.work.score(this.view.whole.version, sent, mark), sent, mark);
        } catch (error) {
          if (isUnclear(error)) this.unsure = (whole) => same(marksOf(whole)[sent], mark);
          if (!isStale(error)) throw error;
          await this.overtaken();
        }
      } catch (error) {
        const unclear = isUnclear(error);
        this.tell({ states: { ...this.view.states, [sent]: unclear ? "failed" : "refused" }, error });
        if (!unclear) continue;
        this.plan(AGAIN_MS);
        return false;
      }
    }
    // A mark that was changed and changed back is as it was.
    const { states } = this.view;
    this.tell({ states: Object.fromEntries(Object.entries(states).map(([id, state]) => [id, state === "refused" ? state : "saved"])) });
    return !Object.values(states).includes("refused");
  }

  private keep(whole: WholeAttempt, question: string, mark: Mark): void {
    this.stored = { ...marksOf(whole), [question]: mark };
    const changed = !same(this.view.marks[question], mark);
    this.tell({ whole, states: { ...this.view.states, [question]: changed ? "waiting" : "saved" }, error: null });
  }

  /** After a lost answer. True when the server has what this page thinks, or exactly what was sent last. */
  private async catchUp(): Promise<boolean> {
    const whole = await this.work.read();
    const { version } = this.view.whole;
    if (whole.version === version || (whole.version === version + 1 && this.unsure?.(whole))) {
      this.unsure = null;
      this.stored = marksOf(whole);
      this.tell({ whole, error: null });
      return true;
    }
    this.merge(whole);
    return false;
  }

  private async overtaken(): Promise<void> {
    this.merge(await this.work.read());
  }

  /** Takes over what another admin left. What waits here stays where nobody else changed the same field. */
  private merge(whole: WholeAttempt): void {
    const { marks } = this.view;
    const base = this.stored;
    this.unsure = null;
    this.stored = marksOf(whole);
    const merged = Object.entries(this.stored).map(([id, their]): [string, Mark] => {
      if (whole.state !== "waiting" || !(id in base)) return [id, their];
      const pointsStay = their.points === base[id].points;
      const commentStays = their.comment.trim() === base[id].comment.trim();
      return [id, { points: pointsStay ? marks[id].points : their.points, comment: commentStays ? marks[id].comment : their.comment }];
    });
    this.tell({ whole, marks: Object.fromEntries(merged), error: null });
    this.work.onOvertaken(whole);
  }

  private plan(ms: number): void {
    this.stopTimer?.();
    this.stopTimer = this.work.after(ms, () => {
      this.stopTimer = null;
      void this.flush();
    });
  }

  private tell(change: Partial<MarksView>): void {
    this.view = { ...this.view, ...change };
    this.work.onView(this.view);
  }
}

/** Whether the attempt is another one than this page thinks. */
const isStale = (error: unknown) =>
  isOvertaken(error) || (error instanceof ProblemError && ["TOTAL_CHANGED", "NOT_ALL_SCORED"].includes(error.problem.code));
