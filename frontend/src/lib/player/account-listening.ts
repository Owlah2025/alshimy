import { getSession, sessionCSRFToken } from "../api/identity";
import { authenticatedRequest, serverNow } from "../api/http";
import { accountMark, checkAccount } from "../identity/account-mark";
import { clearSession, currentCSRFToken, setSession } from "../identity/session";
import { listening, type Change, type Place } from "./listening-store";
import { createListeningSync } from "./listening-sync";

/** The listening of a signed-in student between this browser and the account (spec 007, FR-013). */
export const accountListening = createListeningSync({
  store: listening,
  account: { mark: accountMark, check: checkAccount },
  ready: () => (currentCSRFToken() ? null : sessionCSRFToken()),
  async send(changes: Change[]) {
    // It outlives the page, because the last place is sent while the page goes away.
    await authenticatedRequest("/me/listening", "POST", await sessionCSRFToken(), { changes }, undefined, undefined, true);
  },
  async read() {
    return (await authenticatedRequest<{ data: Place[] }>("/me/listening", "GET"))?.data ?? [];
  },
  async renew() {
    setSession(await getSession());
  },
  signedOut() {
    clearSession();
    listening.announce();
  },
  ahead: () => Date.now() - serverNow(),
});
