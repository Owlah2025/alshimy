import type { AskedQuestion, Attempt, Paper, Sheet, Stored } from "../api/attempts";
import { ProblemError } from "../api/problem";
import type { Countdown } from "./countdown";

/**
 * The answers of a running attempt between this page and the server (contracts/attempts.md; research R10), without a browser,
 * so that its rules can be tested alone. One request at a time; whatever the server did not confirm is in the next one again.
 */

/** Two seconds after the last key, and while somebody goes on writing at least this often. */
const QUIET = 2000;
const WRITING = 10_000;
/** Without a change it asks for the time, and whether this page still has the attempt. */
const IDLE = 20_000;
/** Without an answer it waits so long before the next try; the last one stays. */
const PAUSES = [1000, 2000, 4000, 8000];
/** A refusal for too many requests that does not say how long. */
const TOO_MANY = 60_000;
/** What the server still takes after the end (BR-E6). */
const GRACE = 30_000;
/** One request: so many answers, and so many bytes of them. The server reads 64 KB. */
const MOST_ANSWERS = 30;
const MOST_BYTES = 48 * 1024 - 256;

/**
 * `open`: answers are taken. `submitting`: the student has handed it in, and `ending`: the time is over; both until the server
 * says so. `over`: it is submitted, or nowhere. `elsewhere`: another page has the attempt.
 */
export type PaperPhase = "open" | "submitting" | "ending" | "over" | "elsewhere" | "signed-out";

export type PaperView = {
  /** By the id of the question, as they were typed. */
  answers: Readonly<Record<string, string>>;
  /** Whether the server has them. `unsaved`: it was asked and did not answer. */
  saved: "saved" | "saving" | "unsaved";
  phase: PaperPhase;
  /** The end is so long ago that the server has submitted what it had. */
  late: boolean;
  /** The submitted attempt, when the server sent it. */
  attempt: Attempt | null;
  /** Something that was typed never reached the server before the end. */
  dropped: boolean;
};

type Tools = {
  paper: Pick<Paper, "holder" | "seq" | "questions" | "answers">;
  /** What this page knew before it was loaded again, and may lay over the stored answers. */
  typed: Readonly<Record<string, string>>;
  send: {
    /** `away`: the page is leaving, and the request has to outlive it. */
    store: (sheet: Sheet, away: boolean) => Promise<Stored>;
    submit: (sheet: Sheet) => Promise<Attempt>;
  };
  /** Keeps over a reload what the server has not confirmed; null for nothing. */
  keep: (typed: Record<string, string> | null) => void;
  countdown: Countdown;
  later?: (ms: number, run: () => void) => () => void;
};

const inTheBrowser = (ms: number, run: () => void) => {
  const timer = setTimeout(run, ms);
  return () => clearTimeout(timer);
};

const bytes = (value: unknown) => new TextEncoder().encode(JSON.stringify(value)).length;

export function createPaperStore({ paper, typed, send, keep, countdown, later = inTheBrowser }: Tools) {
  const kinds = new Map<string, AskedQuestion["kind"]>(paper.questions.map(({ id, kind }) => [id, kind]));
  let answers: Record<string, string> = { ...paper.answers };
  /** What the server has of each question. One that is missing here was sent, and nobody knows whether it arrived. */
  const stored = new Map(paper.questions.map(({ id }) => [id, paper.answers[id] ?? ""]));
  /** Texts that the server does not take as they are. */
  const refused = new Map<string, string>();
  let seq = paper.seq;
  let phase: PaperPhase = "open";
  let closed = false;
  let late = false;
  let attempt: Attempt | null = null;
  let dropped = false;

  let going = false;
  /** Send at the next moment, also without a change. */
  let atOnce = false;
  let failures = 0;
  let most = MOST_ANSWERS;
  let notBefore = Number.NEGATIVE_INFINITY;
  /** The server named the time, so nothing shortens it. */
  let told = false;
  let answeredAt = countdown.now();
  let firstChange: number | null = null;
  let lastChange = Number.NEGATIVE_INFINITY;
  let endedAt: number | null = null;
  let stopTimer: (() => void) | null = null;
  let stopTick: (() => void) | null = null;

  const listeners = new Set<() => void>();
  let view = look();

  const given = (id: string) => answers[id] ?? "";
  const unconfirmed = () => [...kinds.keys()].filter((id) => stored.get(id) !== given(id));
  const due = () => unconfirmed().filter((id) => refused.get(id) !== given(id));
  const works = () => !closed && (phase === "open" || phase === "submitting" || phase === "ending");

  function look(): PaperView {
    const waiting = [...kinds.keys()].filter((id) => stored.get(id) !== (answers[id] ?? ""));
    const failing = failures > 0 || waiting.some((id) => refused.get(id) === answers[id]);
    return { answers, saved: waiting.length === 0 ? "saved" : failing ? "unsaved" : "saving", phase, late, attempt, dropped };
  }

  const tell = () => listeners.forEach((listener) => listener());

  function publish(): void {
    const next = look();
    if ((Object.keys(next) as (keyof PaperView)[]).every((name) => next[name] === view[name])) return;
    view = next;
    tell();
  }

  function remember(): void {
    if (closed) return;
    const waiting = unconfirmed();
    keep(waiting.length === 0 || phase === "over" ? null : Object.fromEntries(waiting.map((id) => [id, given(id)])));
  }

  function stop(): void {
    stopTimer?.();
    stopTick?.();
    stopTimer = stopTick = null;
  }

  function finish(end: "over" | "elsewhere" | "signed-out", answer: Attempt | null = null): void {
    if (end === "over") {
      attempt = answer;
      // Handed in by the student, everything was with it. By the server, only what it had.
      dropped = !(answer && answer.state !== "running" && answer.submitted_by === "student") && unconfirmed().length > 0;
    }
    phase = end;
    stop();
    remember();
    publish();
  }

  /** When the next request is due. */
  function plan(): void {
    if (going || !works()) return;
    const now = countdown.now();
    let at = answeredAt + IDLE;
    if (atOnce || phase !== "open") at = now;
    else if (due().length > 0) at = Math.min(lastChange + QUIET, (firstChange ?? now) + WRITING);
    stopTimer?.();
    stopTimer = later(Math.max(0, Math.max(at, notBefore) - now), () => {
      stopTimer = null;
      void go();
    });
  }

  function next(): Sheet["answers"] {
    const batch: Sheet["answers"] = [];
    let size = 0;
    for (const id of due()) {
      const value = given(id) || null;
      const one = kinds.get(id) === "essay" ? { question: id, essay: value } : { question: id, choice: value };
      size += bytes(one) + 1;
      if (batch.length === most || (batch.length > 0 && size > MOST_BYTES)) break;
      batch.push(one);
    }
    return batch;
  }

  async function go(away = false): Promise<void> {
    if (going || !works()) return;
    going = true;
    stopTimer?.();
    stopTimer = null;
    atOnce = false;
    firstChange = null;
    const batch = next();
    const last = phase !== "open" && batch.length === due().length;
    const sent = batch.map(({ question }) => [question, given(question)] as const);
    sent.forEach(([id]) => stored.delete(id));
    seq += 1;
    const sheet: Sheet = { holder: paper.holder, seq, answers: batch };
    const asked = countdown.now();
    try {
      if (last) {
        const answer = await send.submit(sheet);
        if (answer.state !== "running") return finish("over", answer);
        // Its number was not the newest. The next one is.
        countdown.told(answer.remaining_ms, asked);
        notBefore = countdown.now() + PAUSES[0];
      } else {
        const answer = await send.store(sheet, away);
        if (answer.seq === sheet.seq) sent.forEach(([id, value]) => stored.set(id, value));
        else {
          seq = Math.max(seq, answer.seq);
          lastChange = countdown.now();
        }
        countdown.told(answer.remaining_ms, asked);
      }
      failures = 0;
      told = false;
    } catch (error) {
      if (failed(error, sent)) return;
    } finally {
      going = false;
      answeredAt = countdown.now();
    }
    remember();
    publish();
    plan();
  }

  /** What to do without the answer that was hoped for; true when this page is done. */
  function failed(error: unknown, sent: (readonly [string, string])[]): boolean {
    const { status, code } = error instanceof ProblemError ? error.problem : { status: 0, code: "" };
    if (status === 401) return finish("signed-out"), true;
    if (status === 404 || code === "SUBMITTED") return finish("over"), true;
    if (code === "HELD_ELSEWHERE") return finish("elsewhere"), true;
    if (status === 422 && sent.length > 0) {
      // One of them is not taken, and nobody says which. Alone, the others arrive.
      if (sent.length > 1) most = 1;
      else refused.set(...sent[0]);
      atOnce = true;
      return false;
    }
    const pause = PAUSES[Math.min(failures, PAUSES.length - 1)];
    failures += 1;
    told = status === 429;
    notBefore = countdown.now() + (told ? ((error as ProblemError).retryAfter ?? TOO_MANY / 1000) * 1000 : pause);
    return false;
  }

  function seconds(): number {
    return Math.ceil((countdown.left() ?? 0) / 1000);
  }

  function goAtOnce(): void {
    atOnce = true;
    if (!told) notBefore = Number.NEGATIVE_INFINITY;
    plan();
  }

  function checkTime(): void {
    if (!works()) return;
    if (countdown.left() === 0 && phase !== "ending") {
      phase = "ending";
      endedAt = countdown.now();
      goAtOnce();
    }
    if (endedAt !== null && countdown.now() - endedAt >= GRACE) late = true;
    if (countdown.jumped()) goAtOnce();
    publish();
  }

  function tick(): void {
    // At the moment when the shown second changes.
    const left = countdown.left() ?? 0;
    stopTick = later(left % 1000 || 1000, () => {
      checkTime();
      if (!works()) return;
      tell();
      tick();
    });
  }

  const laid = Object.entries(typed).filter(([id]) => kinds.has(id));
  if (laid.length > 0) {
    answers = { ...answers, ...Object.fromEntries(laid) };
    atOnce = true;
    view = look();
  }
  tick();
  plan();

  return {
    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    view: (): PaperView => view,
    /** The seconds that are left, as they are shown. */
    seconds,
    answer(id: string, value: string): void {
      if (!works() || phase !== "open" || !kinds.has(id)) return;
      answers = { ...answers, [id]: value };
      lastChange = countdown.now();
      firstChange ??= lastChange;
      remember();
      publish();
      plan();
    },
    /** The student goes to another question. */
    turn(): void {
      if (works() && due().length > 0) {
        atOnce = true;
        plan();
      }
    },
    submit(): void {
      if (!works() || phase !== "open") return;
      phase = "submitting";
      publish();
      goAtOnce();
    },
    look: checkTime,
    /** The page is in front again, or there is a connection again. */
    back(): void {
      if (!works()) return;
      checkTime();
      goAtOnce();
    },
    /** The page goes out of sight, perhaps for good. */
    away(): void {
      if (works() && due().length > 0) void go(true);
    },
    /** The page leaves this attempt. */
    close(): void {
      if (works() && phase === "open" && due().length > 0) void go(true);
      closed = true;
      stop();
    },
  };
}

export type PaperStore = ReturnType<typeof createPaperStore>;
