import { authenticatedRequest, postJSON } from "./http";
import { currentCSRFToken, setSession, type AuthenticatedSession } from "../identity/session";

export type StudentRegistrationInput = {
  display_name: string;
  email: string;
  password: string;
  /** The site is Arabic only; the registration contract still names the account's language. */
  locale: "ar";
};

/**
 * What the verification screen may know without holding the code.
 *
 * None of it is a secret. `challenge_id` names a challenge and authenticates
 * nobody — presenting it without the code is exactly as useful as presenting
 * nothing. `masked_email` is derived from an address the visitor has already
 * typed. The timestamps describe metering the server applies regardless, and
 * having them is what lets the screen render a truthful countdown instead of
 * guessing.
 */
export type VerificationChallenge = {
  challenge_id: string;
  masked_email: string;
  expires_at: string;
  resend_available_at: string;
  code_length: number;
  maximum_attempts: number;
};

export type RegistrationAccepted = {
  code: "REGISTRATION_REQUEST_ACCEPTED";
  verification: VerificationChallenge;
};

export type VerificationRequestAccepted = {
  code: "VERIFICATION_REQUEST_ACCEPTED";
  verification: VerificationChallenge;
};

/** `humanCheck` is the token of a check made for this form, here and in the three calls like it. */
export function registerStudent(input: StudentRegistrationInput, humanCheck: string) {
  return postJSON<RegistrationAccepted>(
    "/student-registrations",
    input,
    humanCheck,
  );
}

/**
 * The address-addressed recovery path, for a visitor who no longer holds a
 * challenge.
 *
 * It answers identically for a registered, unknown, or already-verified
 * address — a challenge in every case — so the response cannot be read as
 * "this address has an account".
 */
export function requestEmailVerification(
  email: string,
  humanCheck: string
) {
  return postJSON<VerificationRequestAccepted>(
    "/email-verification-requests",
    { email },
    humanCheck
  );
}

/** Replaces the code behind a challenge. The previous code stops working. */
export function resendEmailVerificationCode(
  challengeId: string
) {
  return postJSON<VerificationRequestAccepted>(
    "/email-verification-code-resends",
    { challenge_id: challengeId }
  );
}

/**
 * Proves a code and returns the authenticated session it creates.
 *
 * The Student is signed in by this call. Asking for the password again
 * immediately after they proved control of the mailbox would be a step that
 * establishes nothing the code has not already established.
 */
export function verifyEmailCode(
  challengeId: string,
  code: string
) {
  return postJSON<AuthenticatedSession>(
    "/email-verification-codes",
    { challenge_id: challengeId, code }
  );
}

/**
 * Consumes a pre-OTP verification link.
 *
 * Retained for the migration window only: links delivered before the code flow
 * shipped stay usable until they expire. It activates the Account and returns
 * no session, exactly as it always did.
 */
export function consumeEmailVerification(
  token: string
) {
  return postJSON<{ status: "VERIFIED" }>(
    "/email-verifications",
    { token }
  );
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

/**
 * Requests a password reset link.
 *
 * The response is deliberately uninformative: the server answers identically
 * for unknown, unverified, suspended, and eligible addresses, so callers must
 * not branch on it to say whether an account exists.
 */
export function requestPasswordReset(email: string, humanCheck: string) {
  return postJSON<{ code: "PASSWORD_RESET_REQUEST_ACCEPTED" }>(
    "/password-reset-requests",
    { email },
    humanCheck
  );
}

/**
 * Consumes a reset link and replaces the password.
 *
 * No session is returned. Every family is invalidated server-side, so the
 * caller must sign in normally afterwards.
 */
export function completePasswordReset(
  token: string,
  password: string
) {
  return postJSON<{ status: "PASSWORD_RESET" }>(
    "/password-resets",
    { token, password }
  );
}
