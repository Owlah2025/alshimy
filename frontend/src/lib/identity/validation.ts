import { strings } from "../strings";

/**
 * The client's copy of the backend password floor.
 *
 * It must equal `identity.MinPasswordRunes` in
 * `backend/internal/identity/password.go`; D-100 moved both from 15 to 8 in the
 * same change. This is the only place the number appears on the client — every
 * form, every `minLength`, and every translated sentence is derived from it —
 * so the two layers cannot drift into the state where one accepts a password
 * the other refuses.
 */
export const passwordMinimum = 8;
export const passwordMaximum = 128;

export function codePointLength(value: string) {
  return Array.from(value).length;
}

export function validPassword(value: string) {
  const length = codePointLength(value);
  return length >= passwordMinimum && length <= passwordMaximum;
}

/**
 * Drops what surrounds a pasted address, as the server does: whitespace, and the invisible direction
 * marks that come along when it is copied from Arabic text. Nothing inside the address is touched.
 */
export function trimEmail(value: string) {
  return value.replace(/^[\s\p{Bidi_Control}]+|[\s\p{Bidi_Control}]+$/gu, "");
}

export function validEmail(value: string) {
  const email = trimEmail(value);
  return (
    email.length <= 320 &&
    !/\s/.test(email) &&
    /^[^@]+@[^@]+\.[^@]+$/.test(email)
  );
}

/** The server refuses an address with any character outside ASCII (BR-A7); the forms say why. */
export function asciiEmail(value: string) {
  return /^\p{ASCII}*$/u.test(trimEmail(value));
}

const EMAIL_MAX = 254;

/** What a form of an account says about an address, or null. Only the server knows what the email sender accepts. */
export function emailMistake(typed: string): string | null {
  const email = trimEmail(typed);
  const { noEmail, email: notRight } = strings.public.ask.wrong;
  if (email === "") return noEmail;
  return asciiEmail(email) && validEmail(email) && email.length <= EMAIL_MAX ? null : notRight;
}

/** What it says about a new password, or null. Whether it is an easy one, the server says. */
export function passwordMistake(typed: string): string | null {
  if (validPassword(typed)) return null;
  const { passwordShort, passwordLong } = strings.auth.common;
  return codePointLength(typed) < passwordMinimum ? passwordShort : passwordLong;
}
