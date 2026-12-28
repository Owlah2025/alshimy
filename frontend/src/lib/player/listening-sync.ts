import { ProblemError } from "../api/problem";
import { BATCH, type Account, type Batch, type Change, type createListeningStore, type Place } from "./listening-store";

/**
 * Between the box of the account on this device and the account (spec 007, FR-013 to FR-015; research R7), without a browser,
 * so that its rules can be tested alone. One call at a time; what is not sent stays in the box, also over a reload.
 */

/** A place that moves by itself goes this often … */
const EVERY = 15_000;
/** … and a pause or a mark at once, but no sooner after the last call: the account takes 12 in a minute. */
const SOONEST = 5_000;
/** An older answer is asked for again at the next page, and when the page comes back to the front. */
const FRESH = 30_000;
/** Without an answer, the next try waits twice as long each time, up to this. */
const LONGEST = 240_000;
/** A refusal for too many calls that does not say how long. */
const TOO_MANY = 60_000;

type Tools = {
  store: Pick<ReturnType<typeof createListeningStore>, "unsent" | "told" | "missed" | "fill" | "waiting" | "onUnsent">;
  account: Account;
  /** The form token of the next call is on its way, or null when it is there: a page that goes away has no time to wait. */
  ready: () => Promise<unknown> | null;
  send: (changes: Change[]) => Promise<void>;
  read: () => Promise<Place[]>;
  /** Another form token, after the server refused this page's. */
  renew: () => Promise<void>;
  /** The server says that nobody is signed in here. */
  signedOut: () => void;
  now?: () => number;
  /** How far this device is ahead of the server, in milliseconds. */
  ahead?: () => number;
  later?: (ms: number, run: () => void) => () => void;
};

const inTheBrowser = (ms: number, run: () => void) => {
  const timer = setTimeout(run, ms);
  return () => clearTimeout(timer);
};

export function createListeningSync({ store, account, ready, send, read, renew, signedOut, now = Date.now, ahead = () => 0, later = inTheBrowser }: Tools) {
  /** The call that is on its way. */
  let going: Promise<void> | null = null;
  let timer: { at: number; stop: () => void } | null = null;
  let lastSent = Number.NEGATIVE_INFINITY;
  let notBefore = Number.NEGATIVE_INFINITY;
  let failures = 0;
  let asks = false;
  /** Asked for while a call was on its way. */
  let atOnce = false;
  let soon = false;
  let lastRead = Number.NEGATIVE_INFINITY;
  const sent = new Set<() => void>();

  function plan(at: number): void {
    const due = Math.max(at, notBefore);
    if (timer && timer.at <= due && timer.at >= notBefore) return;
    timer?.stop();
    timer = { at: due, stop: later(Math.max(0, due - now()), () => {
      timer = null;
      void go();
    }) };
  }

  /** When the next call is due, by what waits. */
  function next(): void {
    if (going || account.mark() === null) return;
    const waiting = store.waiting();
    if (atOnce || asks) {
      if (now() < notBefore) plan(notBefore);
      else void go();
    } else if (waiting) plan(lastSent + (soon || waiting === "mark" ? SOONEST : EVERY));
  }

  function failed(error: unknown): "again" | "refused" | "later" {
    const { status, retryAfter } = error instanceof ProblemError ? { status: error.problem.status, retryAfter: error.retryAfter } : { status: 0, retryAfter: null };
    if (status === 401) return signedOut(), "later";
    if (status === 403 && failures === 0) return (failures += 1), "again";
    if (status === 429) notBefore = now() + (retryAfter === null ? TOO_MANY : retryAfter * 1000);
    else if (status >= 400 && status < 500 && status !== 403 && status !== 408) return "refused";
    else notBefore = now() + Math.min(EVERY * 2 ** failures++, LONGEST);
    return "later";
  }

  /** Sends all that waits, then fetches if that was asked for. Returns after the first thing that did not work. */
  async function run(): Promise<void> {
    for (;;) {
      if (!account.check()) asks = true;
      const mark = account.mark();
      if (mark === null) return void (asks = false);
      const sends = store.waiting() !== null;
      if (!sends && !asks) return void (atOnce = soon = false);
      let batch: Batch | null = null;
      let places: Place[] = [];
      try {
        if (sends) {
          lastSent = now();
          atOnce = soon = false;
          // It can take a while, and the changes say how long ago they were.
          const token = ready();
          if (token) await token;
          if (account.mark() !== mark) continue;
          batch = store.unsent(undefined, now());
          await send(batch.changes);
        } else {
          asks = false;
          lastRead = now();
          places = await read();
        }
        failures = 0;
        // Another tab can have signed out since, and somebody else in: the box is not the one that was read.
        if (account.mark() !== mark) continue;
        if (batch) {
          store.told(batch, now());
          if (store.waiting() === null) sent.forEach((tell) => tell());
        } else store.fill(places, ahead());
        if (!asks && (batch?.changes.length ?? 0) < BATCH) return;
      } catch (error) {
        if (!sends) asks = true;
        if (account.mark() !== mark) continue;
        const what = failed(error);
        if (what === "refused" && batch) {
          // It would be refused every time, and stand before everything else.
          store.told(batch, now());
          continue;
        }
        if (batch) store.missed(batch, now());
        if (what === "refused" && !sends) {
          asks = false;
          continue;
        }
        // Without a token nothing was sent that could stand in the way.
        if (what === "refused") notBefore = now() + TOO_MANY;
        if (what !== "again") return;
        await renew().catch(() => {});
      }
    }
  }

  async function go(): Promise<void> {
    if (going) return going;
    going = run();
    try {
      await going;
    } finally {
      going = null;
    }
    next();
  }

  store.onUnsent(next);

  return {
    /** Tells when the account has everything that this device heard. */
    onSent(tell: () => void): () => void {
      sent.add(tell);
      return () => void sent.delete(tell);
    },
    /** The first page of a visit, and a tab that goes by another account now. */
    start(): void {
      asks = account.mark() !== null;
      next();
    },
    /** The sound or the film was paused: nothing more comes for now. */
    soon(): void {
      soon = true;
      next();
    },
    /** The page goes to the back, or for good. */
    away(): void {
      if (store.waiting() === null) return;
      atOnce = true;
      next();
    },
    /** Another page, or this one in front again: the student can have listened elsewhere. */
    look(): void {
      if (now() - lastRead > FRESH) asks = account.mark() !== null;
      next();
    },
    /** Before signing out: what waits is sent, once. */
    async finish(): Promise<void> {
      if (going) await going.catch(() => {});
      if (!account.check() || store.waiting() === null) return;
      asks = false;
      await go();
    },
  };
}
