import { execFileSync } from "child_process";
import fs from "fs";
import type { BrowserContext, Page } from "@playwright/test";
import { e2eDatabaseEnvironment, RUN_STATE_FILE_PATH, SEED_BINARY_PATH } from "../../src/lib/api/e2e-infrastructure";
import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import type { SeededPrincipal } from "./principals";

type IssuedSession = {
  account_id: string;
  role: "STUDENT" | "ADMIN";
  cookie_name: string;
  cookie_value: string;
  csrf_token: string;
};

/**
 * Issues a production-valid session for a seeded account through the real session repository,
 * without spending the login endpoint's per-network budget. The credential is a real opaque
 * session credential in the real `__Host-` cookie; production middleware validates it exactly as
 * it validates a browser login. It is never written to the run-state file and never exposed to
 * browser JavaScript.
 */
export function issueSession(principal: SeededPrincipal): IssuedSession {
  if (!fs.existsSync(RUN_STATE_FILE_PATH)) {
    throw new Error(`E2E run state is missing at ${RUN_STATE_FILE_PATH}; cannot issue a session.`);
  }
  const state = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8"));
  const output = execFileSync(SEED_BINARY_PATH, ["-issue-session", "-email", principal.email], {
    env: { ...process.env, ...e2eDatabaseEnvironment(state.dbName) },
    encoding: "utf-8",
  });
  const session = JSON.parse(output.trim()) as IssuedSession;
  if (!session.cookie_value || !session.csrf_token) {
    throw new Error(`Session issuance returned an unusable session for ${principal.email}.`);
  }
  if (session.account_id !== principal.accountID) {
    throw new Error(
      `Session issuance resolved ${session.account_id} for ${principal.email}, expected ${principal.accountID}.`,
    );
  }
  return session;
}

/**
 * The wait before an admin page in a suite that opens many of them. Each one costs several session
 * lookups, and the API allows 60 a minute from one address: the suites stay inside that limit rather
 * than raise it.
 */
export const ADMIN_PAGE_PACE_MS = 2_500;

/**
 * Signs a browser context in as a seeded account and opens a page in it. The page's session
 * rehydrator resolves the cookie against the real session route on load, so the browser holds its
 * CSRF token exactly as it would after signing in.
 */
export async function signInWithSeededSession(
  context: BrowserContext,
  principal: SeededPrincipal,
): Promise<Page> {
  const session = issueSession(principal);
  const origin = new URL(frontendOrigin());
  await context.addCookies([
    {
      name: session.cookie_name,
      value: session.cookie_value,
      domain: origin.hostname,
      path: "/",
      httpOnly: true,
      // `127.0.0.1` is a trustworthy origin, so the production `__Host-` cookie attributes apply
      // unchanged over loopback HTTP.
      secure: true,
      sameSite: "Strict",
    },
  ]);
  return context.newPage();
}
