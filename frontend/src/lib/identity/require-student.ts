import "server-only";

import { redirect } from "next/navigation";
import { apiRequest, visitorOf } from "./require-admin";
import { passwordChangePath, withReturnTo } from "./return-to";
import { outcomeOfStudentRead, type RefusedReader } from "./student-gate";
import { signInPath } from "./surface-access";

/** Who a refused reader is. Without an answer the refusal stays a fault: "signed out" is only what the API says. */
async function readerOf(cookieHeader: string): Promise<RefusedReader> {
  const response = await apiRequest("/session", cookieHeader);
  if (response.status === 401) return null;
  return response.ok ? ((await response.json()) as RefusedReader) : {};
}

/**
 * One read of the student's own account while `page` renders (`contracts/ui-routes.md`, `/me`). The API checks the session and
 * the role on the read itself, so its answer is the gate: signed out goes to sign in and comes back, an admin goes to the panel.
 */
export async function studentRead<T>(path: string, page: string): Promise<T> {
  const { cookieHeader } = await visitorOf(page);
  const response = await apiRequest(path, cookieHeader);
  const outcome = outcomeOfStudentRead(response.status, response.status === 403 ? await readerOf(cookieHeader) : null);
  switch (outcome.kind) {
    case "allow":
      return (await response.json()) as T;
    case "sign-in":
      return redirect(withReturnTo(signInPath, page));
    case "password-change":
      return redirect(withReturnTo(passwordChangePath, page));
    case "admin":
      return redirect("/admin");
    case "fault":
      throw new Error(`The API of the student's account answered ${outcome.status}.`);
  }
}
