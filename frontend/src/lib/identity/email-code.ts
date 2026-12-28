import type { VerificationChallenge } from "../api/identity";
import { ProblemError } from "../api/problem";
import { clockInCairo } from "../formatters/relative-day";
import { strings } from "../strings";
import { humanCheckMessage } from "./human-check";

export const CODE_LENGTH = 6;

/** What a code is for: an account, or a new password. */
export type CodePurpose = "signup" | "reset";

/**
 * A form that waits for its code, as the page keeps it while somebody looks into the mail app. Nothing in it is a secret:
 * the id opens nothing without the code, and name and password are not here.
 */
export type PendingCode = {
  id: string;
  /** The address as it is shown, or null when the page never had it. */
  masked: string | null;
  expiresAt: string;
  resendAt: string;
  /** How many tries are left. The server counts too, and decides. */
  left: number;
};

/** After "send again" the answer names no address: the server does not say whether it knows one. */
export function pendingCode(challenge: VerificationChallenge, before?: PendingCode): PendingCode {
  return {
    id: challenge.challenge_id,
    masked: challenge.masked_email ?? before?.masked ?? null,
    expiresAt: challenge.expires_at,
    resendAt: challenge.resend_available_at,
    left: challenge.maximum_attempts,
  };
}

const keyOf = (purpose: CodePurpose) => `alshimy.code.v1.${purpose}`;

/** The storage of this tab. A browser that refuses it costs the reload, not the code. */
function inStorage<T>(read: (storage: Storage) => T): T | null {
  try {
    return read(window.sessionStorage);
  } catch {
    return null;
  }
}

export function rememberCode(purpose: CodePurpose, waiting: PendingCode): void {
  inStorage((storage) => storage.setItem(keyOf(purpose), JSON.stringify(waiting)));
}

export function forgetCode(purpose: CodePurpose): void {
  inStorage((storage) => storage.removeItem(keyOf(purpose)));
}

export function recallCode(purpose: CodePurpose): PendingCode | null {
  const kept = inStorage((storage) => JSON.parse(storage.getItem(keyOf(purpose)) ?? "null") as unknown);
  if (typeof kept !== "object" || kept === null) return null;
  const { id, masked, expiresAt, resendAt, left } = kept as Record<string, unknown>;
  if (typeof id !== "string" || typeof expiresAt !== "string" || typeof resendAt !== "string" || !(masked === null || typeof masked === "string")) return null;
  if (typeof left !== "number" || !Number.isInteger(left) || left < 0) return null;
  return { id, masked, expiresAt, resendAt, left };
}

/** The digits of what was typed or pasted: Western, Arabic and Persian ones, without what stands between them. */
export function digitsOf(typed: string): string {
  return typed
    .replace(/[\u0660-\u0669\u06F0-\u06F9]/g, (digit) => String(digit.charCodeAt(0) & 0xf))
    .replace(/[^0-9]/g, "")
    .slice(0, CODE_LENGTH);
}

/** Seconds until a moment of the server, and 0 for one that cannot be read: the server still decides. */
export function secondsUntil(moment: string, now: number): number {
  const at = Date.parse(moment);
  return Number.isNaN(at) ? 0 : Math.max(0, Math.ceil((at - now) / 1000));
}

/** «0:42» */
export function clock(seconds: number): string {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

/** What a form of an account says when it was not taken. */
export function accountMessage(error: unknown): string {
  const checked = humanCheckMessage(error);
  if (checked) return checked;
  if (error instanceof ProblemError) {
    const { code, resume_at } = error.problem;
    if (code === "CODE_LIMIT_REACHED") return strings.auth.code.limit;
    if (code === "EMAIL_DAY_FULL") return dayFull(resume_at ?? "");
    if (code === "RATE_LIMITED") return strings.auth.recover.limited;
  }
  return strings.content.errors.connection;
}

/** The day's emails are used up, until the clock of Cairo says `resumeAt` (D3). */
export function dayFull(resumeAt: string): string {
  const at = new Date(resumeAt);
  return Number.isNaN(at.getTime()) ? strings.auth.code.limit : strings.auth.code.dayFull(clockInCairo(at));
}

/** `stopped`: this code is over, and a new one can be asked for. `over`: the form is, and it starts again. */
export type CodeRefusal = { kind: "wrong" | "stopped" | "over" } | { kind: "soon"; seconds: number } | { kind: "says"; text: string };

export function codeRefusal(error: unknown): CodeRefusal {
  if (error instanceof ProblemError) {
    switch (error.problem.code) {
      case "VERIFICATION_CODE_INVALID":
        return { kind: "wrong" };
      case "VERIFICATION_CODE_EXHAUSTED":
        return { kind: "stopped" };
      case "CODE_REQUEST_OVER":
        return { kind: "over" };
      case "VERIFICATION_CODE_RESEND_TOO_SOON":
        return { kind: "soon", seconds: error.retryAfter ?? 60 };
    }
  }
  return { kind: "says", text: accountMessage(error) };
}

/**
 * One request at a time. A disabled button is only there after the next render, so two presses in one moment would both go
 * out, and each costs a try or an email.
 */
export function onePress(): (action: () => Promise<void>) => Promise<void> {
  let busy = false;
  return async (action) => {
    if (busy) return;
    busy = true;
    try {
      await action();
    } finally {
      busy = false;
    }
  };
}
