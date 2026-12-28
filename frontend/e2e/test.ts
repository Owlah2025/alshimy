import { test as base, type APIResponse, type Browser, type BrowserContext, type Route } from "@playwright/test";

/** What `HUMAN_CHECK_MODE=fixture` accepts, and what Cloudflare's own test keys produce. */
export const DUMMY_TOKEN = "XXXX.DUMMY.TOKEN.XXXX";

/**
 * How the stand-in behaves on a page. A spec sets it before the page opens:
 * `page.addInitScript((plan) => { window.humanCheckPlan = plan }, { … })`.
 */
export type HumanCheckPlan = {
  /** Fails with this code of Cloudflare's. */
  error?: string;
  /** Shows a box and waits until the visitor presses it. */
  asks?: boolean;
  /** Gives this token in place of the good one. */
  token?: string;
};

declare global {
  interface Window {
    humanCheckPlan?: HumanCheckPlan;
    /** The form of every check that was made on this page. */
    humanChecks?: string[];
  }
}

/** Runs in the page, in place of Cloudflare's script. */
function standIn(dummyToken: string) {
  type Options = Record<string, unknown> & { action: string };
  const call = (options: Options, name: string, ...values: unknown[]) =>
    (options[name] as (...given: unknown[]) => unknown)(...values);
  let made = 0;
  window.humanChecks = [];
  (window as unknown as { turnstile: unknown }).turnstile = {
    render(box: HTMLElement, options: Options) {
      made += 1;
      const widget = document.createElement("div");
      widget.id = `human-check-${made}`;
      box.append(widget);
      window.humanChecks!.push(options.action);
      setTimeout(() => {
        const plan = window.humanCheckPlan ?? {};
        const pass = () => call(options, "callback", plan.token ?? dummyToken);
        if (plan.error) {
          call(options, "error-callback", plan.error);
          return;
        }
        if (!plan.asks) {
          pass();
          return;
        }
        call(options, "before-interactive-callback");
        const button = document.createElement("button");
        button.type = "button";
        button.textContent = "تأكّد إنك إنسان";
        // The size of Cloudflare's own box: https://developers.cloudflare.com/turnstile/ ("flexible").
        button.style.cssText = "display:block;width:100%;min-width:300px;height:65px";
        button.onclick = pass;
        widget.append(button);
      }, 0);
      return widget.id;
    },
    remove: (id: string) => document.getElementById(id)?.remove(),
  };
}

/**
 * Reads a page of the web server for a test that changes something in it. The server closes a connection that was idle
 * for five seconds, and when that happens as the next page is asked for, the page has to be asked for again. A browser
 * does so by itself.
 */
export function readPage(route: Route): Promise<APIResponse> {
  return route.fetch({ maxRetries: 2 });
}

async function answerForCloudflare(context: BrowserContext): Promise<void> {
  await context.route("https://challenges.cloudflare.com/**", (route) =>
    route.fulfill({
      contentType: "application/javascript",
      body: `(${standIn.toString()})(${JSON.stringify(DUMMY_TOKEN)});`,
    }),
  );
}

/**
 * The `test` of every spec. No suite talks to Cloudflare: each browser context, also one that a spec
 * opens itself, gets this stand-in for the script of the human check (spec 009, research R6). The
 * API runs with `HUMAN_CHECK_MODE=fixture` and still refuses every other token.
 */
export const test = base.extend<object, { browser: Browser }>({
  browser: [
    async ({ browser }, use) => {
      const open = browser.newContext.bind(browser);
      browser.newContext = async (options) => {
        const context = await open(options);
        await answerForCloudflare(context);
        return context;
      };
      await use(browser);
      browser.newContext = open;
    },
    { scope: "worker" },
  ],
});

export { expect } from "@playwright/test";
