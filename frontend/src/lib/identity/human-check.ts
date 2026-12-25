import { humanCheckSiteKey } from "../api/http";
import { ProblemError } from "../api/problem";
import { strings } from "../strings";

/**
 * The check that the visitor is a person: Cloudflare Turnstile (spec 009, FR-012 to FR-017).
 *
 * It runs in the background while the form is filled in. A check is good for one submit, whatever
 * the server answered, and for less than five minutes.
 */

/** The form a check is made for. The server refuses a check that was made on another one. */
export type HumanCheckAction = "signin" | "signup" | "verify" | "reset" | "ask";

/**
 * `failed`: Cloudflare does not take the visitor for a person. `unavailable`: the check does not
 * work for anyone. `blocked`: this browser did not open it.
 */
export type HumanCheckFailure = "failed" | "unavailable" | "blocked";

export class HumanCheckError extends Error {
  constructor(readonly failure: HumanCheckFailure) {
    super(`The human check ended with "${failure}".`);
  }
}

type WidgetOptions = {
  sitekey: string;
  action: string;
  language: string;
  theme: "light" | "dark";
  size: "flexible";
  appearance: "interaction-only";
  retry: "never";
  "refresh-expired": "never";
  "response-field": false;
  "feedback-enabled": false;
  callback: (token: string) => void;
  "before-interactive-callback": () => void;
  "error-callback": (code?: string) => boolean;
  "timeout-callback": () => void;
  "unsupported-callback": () => boolean;
};

export type Turnstile = {
  render: (box: HTMLElement, options: WidgetOptions) => string | null | undefined;
  remove: (widget: string) => void;
};

/** What the check needs from the page; a test hands in its own. */
export type HumanCheckPage = {
  box: () => HTMLElement | null;
  siteKey: () => Promise<string>;
  turnstile: () => Promise<Turnstile>;
  dark: () => boolean;
  now: () => number;
};

const scriptAddress = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
const scriptPatienceMs = 10_000;
/** How long a check may say nothing at all, for a browser that keeps Cloudflare's box from opening. */
const quietPatienceMs = 30_000;
/** Cloudflare refuses a token after five minutes; one minute is left for the way to the server. */
const freshForMs = 4 * 60_000;

/** One check on its way to one submit. `madeAt` is when its token arrived. */
type Check = { token: Promise<string>; madeAt: number | null };

export class HumanCheck {
  private next: Check | null = null;
  private readonly open = new Set<() => void>();
  private closed = false;

  constructor(
    private readonly action: HumanCheckAction,
    private readonly page: HumanCheckPage,
  ) {}

  /** Starts a check in the background. If it fails, the next submit makes another one and tells. */
  prepare(): void {
    if (!this.closed && !this.usable()) this.next = this.start();
  }

  /** Sends one request with a check of its own. After a refusal the next check is made right away. */
  async send<T>(request: (token: string) => Promise<T>): Promise<T> {
    const check = this.usable() ?? this.start();
    this.next = null;
    const token = await check.token;
    try {
      return await request(token);
    } catch (error) {
      this.prepare();
      throw error;
    }
  }

  /** Ends whatever still runs, when the form leaves the page. */
  close(): void {
    this.closed = true;
    this.next = null;
    this.open.forEach((end) => end());
  }

  private usable(): Check | null {
    const check = this.next;
    if (!check) return null;
    return check.madeAt === null || this.page.now() - check.madeAt < freshForMs ? check : null;
  }

  private start(): Check {
    const check: Check = { token: this.ask(), madeAt: null };
    check.token.then(
      () => {
        check.madeAt = this.page.now();
      },
      () => {
        if (this.next === check) this.next = null;
      },
    );
    return check;
  }

  private async ask(): Promise<string> {
    const [turnstile, sitekey] = await Promise.all([this.page.turnstile(), this.page.siteKey()]);
    const box = this.page.box();
    if (this.closed || !box) throw new HumanCheckError("blocked");

    return new Promise<string>((resolve, reject) => {
      let id: string | null | undefined;
      const finish = (settle: () => void) => {
        clearTimeout(patience);
        this.open.delete(end);
        delete box.dataset.asking;
        settle();
        // Not from inside the widget's own callback: it still works on its box there.
        setTimeout(() => {
          if (id) turnstile.remove(id);
        }, 0);
      };
      const fail = (failure: HumanCheckFailure) => finish(() => reject(new HumanCheckError(failure)));
      const end = () => fail("blocked");
      const patience = setTimeout(end, quietPatienceMs);
      this.open.add(end);
      try {
        id = turnstile.render(box, {
          sitekey,
          action: this.action,
          language: "ar",
          theme: this.page.dark() ? "dark" : "light",
          size: "flexible",
          appearance: "interaction-only",
          // One answer for one check. What happens next is decided at the submit.
          retry: "never",
          "refresh-expired": "never",
          "response-field": false,
          "feedback-enabled": false,
          callback: (token) => finish(() => resolve(token)),
          // A person who is asked something may take their time.
          "before-interactive-callback": () => {
            clearTimeout(patience);
            box.dataset.asking = "";
          },
          // `true` tells Cloudflare's script that the page deals with the error.
          "error-callback": (code) => {
            fail(failureOfCode(code));
            return true;
          },
          "timeout-callback": () => fail("failed"),
          "unsupported-callback": () => {
            fail("blocked");
            return true;
          },
        });
      } catch {
        fail("unavailable");
        return;
      }
      if (!id) fail("unavailable");
    });
  }
}

/** Cloudflare's codes: https://developers.cloudflare.com/turnstile/troubleshooting/client-side-errors/error-codes/ */
export function failureOfCode(code?: string): HumanCheckFailure {
  const text = String(code ?? "");
  if (text === "200500") return "blocked";
  // The site key is wrong, switched off, or not meant for this address.
  if (/^(1101|1102|4000)/.test(text)) return "unavailable";
  return "failed";
}

/** The message for an error that comes from the check, or null when it is about something else. */
export function humanCheckMessage(error: unknown): string | null {
  const texts = strings.auth.humanCheck;
  if (error instanceof HumanCheckError) return texts[error.failure];
  if (error instanceof ProblemError) {
    if (error.problem.code === "HUMAN_CHECK_FAILED") return texts.failed;
    if (error.problem.code === "HUMAN_CHECK_UNAVAILABLE") return texts.unavailable;
  }
  return null;
}

let script: Promise<Turnstile> | null = null;

const loadedTurnstile = () => (window as { turnstile?: Turnstile }).turnstile;

/** Whether Cloudflare's script is on this page. It stays there when the visitor goes on without a full load. */
export function humanCheckOnBoard(): boolean {
  return script !== null || loadedTurnstile() !== undefined;
}

/** Loads Cloudflare's script, once a page. After a failure the next check tries again. */
export function loadTurnstile(): Promise<Turnstile> {
  const present = loadedTurnstile();
  if (present) return Promise.resolve(present);
  script ??= new Promise<Turnstile>((resolve, reject) => {
    const element = document.createElement("script");
    element.src = scriptAddress;
    element.async = true;
    const give = () => {
      const loaded = loadedTurnstile();
      clearTimeout(patience);
      if (loaded) {
        resolve(loaded);
        return;
      }
      element.remove();
      script = null;
      reject(new HumanCheckError("blocked"));
    };
    const patience = setTimeout(give, scriptPatienceMs);
    element.onload = give;
    element.onerror = give;
    document.head.append(element);
  });
  return script;
}

/** The check of a form on this page, with the box in which Cloudflare may ask the visitor something. */
export function humanCheckOnPage(action: HumanCheckAction, box: () => HTMLElement | null): HumanCheck {
  return new HumanCheck(action, {
    box,
    siteKey: humanCheckSiteKey,
    turnstile: loadTurnstile,
    dark: () => document.documentElement.classList.contains("dark"),
    now: Date.now,
  });
}
