import { authenticatedRequest, postJSON } from "./http";
import { currentCSRFToken, setSession, type AuthenticatedSession } from "../identity/session";

export type SignUpInput = { full_name: string; email: string; password: string };

/**
 * What a page may know of a code that was asked for. None of it is a secret: the id opens nothing without the code, and the
 * masked address comes from one the visitor typed. After "send again" it is not there. It is the same for every address, so
 * it does not say whether one has an account (FR-004).
 */
export type VerificationChallenge = {
  challenge_id: string;
  masked_email?: string;
  expires_at: string;
  resend_available_at: string;
  code_length: number;
  maximum_attempts: number;
};

type CodeAsked = { verification: VerificationChallenge };

/** `humanCheck` is the token of a check made for this form, here and in the calls like it. */
export async function signUp(input: SignUpInput, humanCheck: string): Promise<VerificationChallenge> {
  return (await postJSON<CodeAsked>("/student-registrations", input, humanCheck)).verification;
}

/** Sends another code for a form, of an account or of a new password. The one before stops working. */
export async function askForAnotherCode(challengeID: string): Promise<VerificationChallenge> {
  return (await postJSON<CodeAsked>("/email-verification-code-resends", { challenge_id: challengeID })).verification;
}

/** Proves the code of a sign-up: only now there is an account, and this browser is signed in to it. */
export function proveSignUpCode(challengeID: string, code: string) {
  return postJSON<AuthenticatedSession>("/email-verification-codes", { challenge_id: challengeID, code });
}

/**
 * Signs in and creates one server-managed session family.
 *
 * Login sits behind the same anonymous origin/CSRF admission boundary as
 * registration, so it reuses `postJSON`. The response carries the session
 * representation; the credential itself arrives only as a `__Host-` cookie.
 */
export function createSession(
  email: string,
  password: string,
  humanCheck: string
) {
  return postJSON<AuthenticatedSession>(
    "/sessions",
    { email, password },
    humanCheck
  );
}

/**
 * Resolves the current cookie and rehydrates the in-memory CSRF token after a
 * reload. This read does not rotate credentials or extend idle expiry.
 */
export function getSession() {
  return authenticatedRequest<AuthenticatedSession>(
    "/session",
    "GET"
  ) as Promise<AuthenticatedSession>;
}

/**
 * The session's CSRF token for a change. When the page has just loaded and does not hold it yet, the
 * session is read first, so a quick visitor is not told that they are signed out.
 */
export async function sessionCSRFToken(): Promise<string> {
  const held = currentCSRFToken();
  if (held) return held;
  const session = await getSession();
  setSession(session);
  return session.csrf_token;
}

/** Deliberately rotates the credential and CSRF token together. */
export function renewSession(csrf: string) {
  return authenticatedRequest<AuthenticatedSession>(
    "/session-renewals",
    "POST",
    csrf,
  ) as Promise<AuthenticatedSession>;
}

/** Revokes the current family server-side, then clears the cookie. */
export function deleteSession(csrf: string) {
  return authenticatedRequest<null>("/session", "DELETE", csrf);
}

/** One place the account is signed in. `id` names it and opens nothing. */
export type OwnSession = {
  id: string;
  current: boolean;
  signed_in_at: string;
  last_used_at: string;
  ends_at: string;
};

/** The student's own account, as `GET /me` has it. */
export type StudentProfile = {
  name: string;
  /** Three words, as an exam asks for. An account of before may have fewer. */
  name_complete: boolean;
  name_locked: boolean;
  email: string;
  /** Null while the site has no bot. */
  telegram: { linked: boolean; dropped: boolean } | null;
};

/** The link that connects the bot: once, for ten minutes (BR-A5). */
export function newTelegramLink(csrf: string) {
  return authenticatedRequest<{ url: string; expires_at: string }>("/me/telegram", "POST", csrf) as Promise<{ url: string; expires_at: string }>;
}

export function disconnectTelegram(csrf: string) {
  return authenticatedRequest<null>("/me/telegram", "DELETE", csrf);
}

/** One series that the student began (`GET /me/series`). */
export type BegunSeries = { title: string; slug: string; image: string | null; heard: number; lessons: number; at: string | null };

export function readProfile() {
  return authenticatedRequest<StudentProfile>("/me", "GET") as Promise<StudentProfile>;
}

/** Corrects the student's own name, while it is open (BR-A3). */
export function renameStudent(name: string, csrf: string) {
  return authenticatedRequest<StudentProfile>("/me", "PATCH", csrf, { name }) as Promise<StudentProfile>;
}

/** The password once more: for ten minutes the session may do what cannot be taken back. */
export async function confirmSession(password: string): Promise<void> {
  await authenticatedRequest<null>("/session-confirmations", "POST", await sessionCSRFToken(), { password });
}

/** Deletes the own account with all that belongs to it. The password must have been typed just now (`confirmSession`). */
export function deleteStudent(csrf: string) {
  return authenticatedRequest<null>("/me", "DELETE", csrf);
}

/** Ends every session of the account, this one too, then clears the cookie. */
export function deleteAllSessions(csrf: string) {
  return authenticatedRequest<null>("/sessions", "DELETE", csrf);
}

/**
 * Changes the signed-in account's own password.
 *
 * This is the only authenticated route a principal whose credential is
 * CHANGE_REQUIRED may reach, and completing it is what clears that state. The
 * server rotates the session in the same transaction, so the response carries a
 * fresh CSRF token and installs a fresh `__Host-` cookie — the caller must
 * store the returned session, because the one it authenticated with is
 * superseded the moment this resolves.
 */
export function changePassword(
  currentPassword: string,
  newPassword: string,
  csrf: string
) {
  return authenticatedRequest<AuthenticatedSession>(
    "/password-changes",
    "POST",
    csrf,
    { current_password: currentPassword, new_password: newPassword },
  ) as Promise<AuthenticatedSession>;
}

/** Asks for the code of a new password. The answer is the same for every address, whoever it belongs to. */
export async function requestPasswordReset(email: string, humanCheck: string): Promise<VerificationChallenge> {
  return (await postJSON<CodeAsked>("/password-reset-requests", { email }, humanCheck)).verification;
}

/** Proves that code. The token it brings can change the password once, for 15 minutes, and stays in the page's memory. */
export function proveResetCode(challengeID: string, code: string) {
  return postJSON<{ token: string; expires_at: string }>("/password-reset-codes", { challenge_id: challengeID, code });
}

/** Sets the new password and ends every session of the account. Nobody is signed in by it. */
export function completePasswordReset(token: string, password: string) {
  return postJSON<{ status: "PASSWORD_RESET" }>("/password-resets", { token, password });
}
