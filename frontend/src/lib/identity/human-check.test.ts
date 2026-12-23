import assert from "node:assert/strict";
import { afterEach, beforeEach, mock, test } from "node:test";

import { ProblemError } from "../api/problem";
import { strings } from "../strings";
import {
  failureOfCode,
  HumanCheck,
  HumanCheckError,
  humanCheckMessage,
  loadTurnstile,
  type HumanCheckPage,
  type Turnstile,
} from "./human-check";

type Options = Parameters<Turnstile["render"]>[1];

/** Cloudflare's script as this page sees it, with every widget it was asked for. */
function makePage(changes: Partial<HumanCheckPage> = {}) {
  const widgets: Options[] = [];
  const removed: string[] = [];
  const box = { dataset: {} as Record<string, string> };
  const clock = { now: 1_000_000 };
  const page: HumanCheckPage = {
    box: () => box as unknown as HTMLElement,
    siteKey: async () => "site-key",
    turnstile: async () => ({
      render: (_, options) => {
        widgets.push(options);
        return `widget-${widgets.length}`;
      },
      remove: (widget) => void removed.push(widget),
    }),
    dark: () => false,
    now: () => clock.now,
    ...changes,
  };
  return { page, widgets, removed, box, clock };
}

/** Lets everything that waits on a promise go on. */
async function settle() {
  for (let turn = 0; turn < 20; turn += 1) await Promise.resolve();
}

const failsWith = (failure: string) => (error: unknown) =>
  error instanceof HumanCheckError && error.failure === failure;

beforeEach(() => mock.timers.enable({ apis: ["setTimeout"] }));
afterEach(() => mock.timers.reset());

test("a check is made in the background and used by the submit", async () => {
  const { page, widgets, removed } = makePage({ dark: () => true });
  const check = new HumanCheck("signin", page);
  check.prepare();
  check.prepare();
  await settle();
  assert.equal(widgets.length, 1);
  assert.deepEqual(
    [widgets[0].sitekey, widgets[0].action, widgets[0].language, widgets[0].theme, widgets[0].appearance],
    ["site-key", "signin", "ar", "dark", "interaction-only"],
  );
  widgets[0].callback("token-1");
  await settle();
  assert.equal(await check.send(async (token) => token), "token-1");
  assert.equal(widgets.length, 1);
  mock.timers.tick(0);
  assert.deepEqual(removed, ["widget-1"]);
});

test("a submit waits for a check that is still running", async () => {
  const { page, widgets } = makePage();
  const check = new HumanCheck("signup", page);
  check.prepare();
  const sent = check.send(async (token) => token);
  await settle();
  widgets[0].callback("token-1");
  assert.equal(await sent, "token-1");
  assert.equal(widgets.length, 1);
});

test("a check is used for one submit only, also after a good answer", async () => {
  const { page, widgets } = makePage();
  const check = new HumanCheck("reset", page);
  for (const expected of ["token-1", "token-2"]) {
    const sent = check.send(async (token) => token);
    await settle();
    widgets[widgets.length - 1].callback(expected);
    assert.equal(await sent, expected);
  }
  assert.equal(widgets.length, 2);
});

test("two submits at once get a check each", async () => {
  const { page, widgets } = makePage();
  const check = new HumanCheck("verify", page);
  check.prepare();
  const both = Promise.all([check.send(async (token) => token), check.send(async (token) => token)]);
  await settle();
  widgets[0].callback("token-1");
  widgets[1].callback("token-2");
  assert.deepEqual(await both, ["token-1", "token-2"]);
});

test("a refused request makes the next check by itself", async () => {
  const { page, widgets } = makePage();
  const check = new HumanCheck("signin", page);
  check.prepare();
  await settle();
  widgets[0].callback("token-1");
  await settle();
  const refused = new Error("wrong password");
  await assert.rejects(check.send(async () => Promise.reject(refused)), refused);
  await settle();
  assert.equal(widgets.length, 2);
  widgets[1].callback("token-2");
  await settle();
  assert.equal(await check.send(async (token) => token), "token-2");
  assert.equal(widgets.length, 2);
});

test("a check older than four minutes is made again", async () => {
  for (const [age, expected] of [[4 * 60_000 - 1, "token-1"], [4 * 60_000, "token-2"]] as const) {
    const { page, widgets, clock } = makePage();
    const check = new HumanCheck("signin", page);
    check.prepare();
    await settle();
    widgets[0].callback("token-1");
    await settle();
    clock.now += age;
    const sent = check.send(async (token) => token);
    await settle();
    widgets[1]?.callback("token-2");
    assert.equal(await sent, expected);
  }
});

test("a check that failed in the background is tried again at the submit", async () => {
  const { page, widgets } = makePage();
  const check = new HumanCheck("signin", page);
  check.prepare();
  await settle();
  assert.equal(widgets[0]["error-callback"]("300030"), true);
  await settle();
  const sent = check.send(async (token) => token);
  await settle();
  widgets[1].callback("token-2");
  assert.equal(await sent, "token-2");
});

test("what went wrong becomes one of three messages, and the request is not sent", async () => {
  const cases: Array<[(options: Options) => void, string]> = [
    [(options) => options["error-callback"]("600010"), "failed"],
    [(options) => options["timeout-callback"](), "failed"],
    [(options) => options["error-callback"]("110200"), "unavailable"],
    [(options) => options["error-callback"]("200500"), "blocked"],
    [(options) => options["unsupported-callback"](), "blocked"],
    [() => mock.timers.tick(30_000), "blocked"],
  ];
  for (const [happen, failure] of cases) {
    const { page, widgets } = makePage();
    let sent = false;
    const sending = check(page).send(async () => {
      sent = true;
    });
    await settle();
    happen(widgets[0]);
    await assert.rejects(sending, failsWith(failure));
    assert.equal(sent, false);
  }
  function check(page: HumanCheckPage) {
    return new HumanCheck("signin", page);
  }
});

test("a widget that cannot be made means that the check does not work", async () => {
  for (const render of [
    () => undefined,
    () => {
      throw new Error("invalid site key");
    },
  ]) {
    const { page } = makePage({ turnstile: async () => ({ render, remove: () => undefined }) });
    await assert.rejects(new HumanCheck("signin", page).send(async () => 1), failsWith("unavailable"));
  }
});

test("the box is marked only while the visitor is asked, who may take their time", async () => {
  const { page, widgets, box } = makePage();
  const sent = new HumanCheck("signin", page).send(async (token) => token);
  await settle();
  assert.equal("asking" in box.dataset, false);
  widgets[0]["before-interactive-callback"]();
  assert.equal("asking" in box.dataset, true);
  mock.timers.tick(5 * 60_000);
  widgets[0].callback("token-1");
  assert.equal("asking" in box.dataset, false);
  assert.equal(await sent, "token-1");
});

test("leaving the page ends a running check", async () => {
  const { page, widgets, removed } = makePage();
  const check = new HumanCheck("signin", page);
  check.prepare();
  await settle();
  check.close();
  mock.timers.tick(0);
  assert.deepEqual(removed, ["widget-1"]);
  check.prepare();
  await settle();
  assert.equal(widgets.length, 1);
});

test("Cloudflare's error codes", () => {
  for (const [code, failure] of [
    ["110100", "unavailable"],
    ["110110", "unavailable"],
    ["110200", "unavailable"],
    ["400020", "unavailable"],
    ["400070", "unavailable"],
    ["200500", "blocked"],
    ["110600", "failed"],
    ["110620", "failed"],
    ["300010", "failed"],
    ["600010", "failed"],
    [undefined, "failed"],
  ] as const) {
    assert.equal(failureOfCode(code), failure, String(code));
  }
});

test("the messages of the check, and none for other errors", () => {
  const problem = (code: string) =>
    new ProblemError({ type: "about:blank", title: "", status: 403, code } as ConstructorParameters<typeof ProblemError>[0]);
  const texts = strings.auth.humanCheck;
  assert.equal(humanCheckMessage(new HumanCheckError("blocked")), texts.blocked);
  assert.equal(humanCheckMessage(problem("HUMAN_CHECK_FAILED")), texts.failed);
  assert.equal(humanCheckMessage(problem("HUMAN_CHECK_UNAVAILABLE")), texts.unavailable);
  assert.equal(humanCheckMessage(problem("RATE_LIMITED")), null);
  assert.equal(humanCheckMessage(new Error("offline")), null);
});

/** The two globals the loader touches, with every script it asked for. */
function makeDocument() {
  const scripts: Array<{ src?: string; onload?: () => void; onerror?: () => void; gone?: boolean; remove: () => void }> = [];
  const page = globalThis as unknown as Record<string, unknown>;
  const before = { document: page.document, window: page.window };
  const window: { turnstile?: Turnstile } = {};
  page.window = window;
  page.document = {
    createElement: () => {
      const script: (typeof scripts)[number] = { remove: () => void (script.gone = true) };
      return script;
    },
    head: { append: (script: (typeof scripts)[number]) => void scripts.push(script) },
  };
  return { scripts, window, restore: () => Object.assign(page, before) };
}

test("the script is loaded once, given ten seconds, and asked for again after a failure", async () => {
  const { scripts, window, restore } = makeDocument();
  try {
    const slow = loadTurnstile();
    assert.equal(loadTurnstile(), slow);
    assert.equal(scripts.length, 1);
    assert.match(scripts[0].src ?? "", /^https:\/\/challenges\.cloudflare\.com\/turnstile\/v0\/api\.js\?render=explicit$/);
    mock.timers.tick(9_999);
    assert.equal(scripts[0].gone, undefined);
    mock.timers.tick(1);
    await assert.rejects(slow, failsWith("blocked"));
    assert.equal(scripts[0].gone, true);

    const refused = loadTurnstile();
    scripts[1].onerror?.();
    await assert.rejects(refused, failsWith("blocked"));

    const good = loadTurnstile();
    window.turnstile = { render: () => "widget", remove: () => undefined };
    scripts[2].onload?.();
    assert.equal(await good, window.turnstile);
    assert.equal(await loadTurnstile(), window.turnstile);
    assert.equal(scripts.length, 3);
  } finally {
    restore();
  }
});
