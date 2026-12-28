import assert from "node:assert/strict";
import test from "node:test";

import { humanCheckSiteKey, postJSON, readJSONResponse, serverNow } from "./http";

test("postJSON refreshes an anonymous CSRF token once after a stale-token rejection", async () => {
  const originalFetch = globalThis.fetch;
  const calls: Array<{ url: string; token: string | null; language: string | null }> = [];
  let bootstrapCount = 0;
  let postCount = 0;

  globalThis.fetch = async (input, init) => {
    const url = String(input);
    const headers = new Headers(init?.headers);
    if (url.endsWith("/session/bootstrap")) {
      bootstrapCount += 1;
      return new Response(JSON.stringify({ csrf_token: `csrf-${bootstrapCount}` }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }
    postCount += 1;
    calls.push({ url, token: headers.get("X-CSRF-Token"), language: headers.get("Accept-Language") });
    if (postCount === 1) {
      return new Response(
        JSON.stringify({ code: "CSRF_VALIDATION_FAILED", status: 403, title: "rejected", type: "about:blank" }),
        { status: 403, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    return new Response(JSON.stringify({ code: "OK" }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
  };

  try {
    const result = await postJSON<{ code: string }>("/sessions", { email: "a@example.test" });
    assert.deepEqual(result, { code: "OK" });
    assert.equal(bootstrapCount, 2);
    assert.deepEqual(calls.map((call) => call.token), ["csrf-1", "csrf-2"]);
    // The site is Arabic only: every request asks for Arabic problem details.
    assert.deepEqual(calls.map((call) => call.language), ["ar", "ar"]);
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("postJSON keeps the human check for its one repeat, and sends no empty header without one", async () => {
  const originalFetch = globalThis.fetch;
  const checks: Array<string | null> = [];
  globalThis.fetch = async (input, init) => {
    if (String(input).endsWith("/session/bootstrap")) {
      return Response.json({ csrf_token: "csrf", human_check: { site_key: "site-key" } });
    }
    checks.push(new Headers(init?.headers).get("X-Human-Check"));
    return checks.length === 1
      ? Response.json({ code: "CSRF_VALIDATION_FAILED", status: 403, title: "rejected", type: "about:blank" }, { status: 403 })
      : Response.json({ code: "OK" });
  };
  try {
    await postJSON("/sessions", {}, "check-token");
    await postJSON("/password-resets", {});
    assert.deepEqual(checks, ["check-token", "check-token", null]);
    assert.equal(await humanCheckSiteKey(), "site-key");
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("the time of the server comes from its last answer, whatever the device says", async () => {
  const answer = (date: string | null) => new Response("{}", { headers: date === null ? {} : { Date: date } });
  await readJSONResponse(answer(new Date(Date.now() - 600_000).toUTCString()));
  assert.ok(Math.abs(serverNow() - (Date.now() - 600_000)) < 2_000);
  await readJSONResponse(answer(null));
  assert.ok(Math.abs(serverNow() - (Date.now() - 600_000)) < 2_000, "an answer without a time changes nothing");
  await readJSONResponse(answer(new Date().toUTCString()));
  assert.ok(Math.abs(serverNow() - Date.now()) < 2_000);
});
