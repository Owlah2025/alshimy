"use client";

import * as React from "react";
import { useSite } from "@/components/site-provider";
import { disconnectTelegram, newTelegramLink, readProfile, sessionCSRFToken, type StudentProfile } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import { accountMessage, onePress } from "@/lib/identity/email-code";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.account.telegram;

/** After «اربط تليجرام»: how often, and for how long, the page asks whether Start was pressed. */
const ASK_EVERY_MS = 5_000;
const ASK_FOR_MS = 120_000;

type Connection = NonNullable<StudentProfile["telegram"]>;

/** Whether results go to Telegram, and connecting or ending that (Account artboard, D10; BR-A5). */
export function TelegramLine({ initial }: { initial: Connection }) {
  const site = useSite();
  const [connection, setConnection] = React.useState<Connection>(initial);
  /** The link that waits for Start, and until when the page asks about it. */
  const [waiting, setWaiting] = React.useState<{ url: string; until: number } | null>(null);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const press = React.useRef(onePress());
  const { linked } = connection;

  React.useEffect(() => {
    if (!waiting) return;
    let over = false;
    const ask = async () => {
      const profile = await readProfile().catch(() => null);
      // Without an answer it is asked again. An account that was connected before is so until the new link is used.
      if (over || !profile?.telegram?.linked) return;
      setConnection(profile.telegram);
      setWaiting(null);
    };
    const timer = window.setInterval(() => {
      if (Date.now() > waiting.until) setWaiting(null);
      else if (document.visibilityState === "visible") void ask();
    }, ASK_EVERY_MS);
    // Back from the app of Telegram.
    const seen = () => document.visibilityState === "visible" && void ask();
    document.addEventListener("visibilitychange", seen);
    return () => {
      over = true;
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", seen);
    };
  }, [waiting]);

  const act = (action: () => Promise<void>) =>
    void press.current(async () => {
      setBusy(true);
      setError(null);
      try {
        await action();
      } catch (failure) {
        setError(failure instanceof ProblemError && failure.problem.code === "TELEGRAM_OFF" ? words.off : accountMessage(failure));
      } finally {
        setBusy(false);
      }
    });

  const connect = () => {
    // A window that opens only after the answer would be blocked, so an empty one waits for its address.
    const bot = window.open("about:blank", "_blank");
    if (bot) bot.opener = null;
    act(async () => {
      try {
        const { url } = await newTelegramLink(await sessionCSRFToken());
        bot?.location.replace(url);
        setWaiting({ url, until: Date.now() + ASK_FOR_MS });
      } catch (failure) {
        bot?.close();
        throw failure;
      }
    });
  };
  const disconnect = () =>
    act(async () => {
      await disconnectTelegram(await sessionCSRFToken());
      setConnection({ linked: false, dropped: false });
    });

  return (
    <section aria-label={words.title} className="mt-3 rounded-lg border border-border bg-card px-3.5 py-3" data-testid="account-telegram">
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <h2 className="font-body text-[15px] font-semibold leading-normal text-foreground">{words.title}</h2>
          <p role="status" className={cn("text-[13px]", linked ? "text-badge-completed-foreground" : connection.dropped && !waiting ? "text-badge-ongoing-foreground" : "text-muted-foreground")}>
            {linked ? (
              words.linked
            ) : waiting ? (
              <>
                {words.press}{" "}
                <a href={waiting.url} target="_blank" rel="noopener noreferrer" className="font-medium text-primary underline underline-offset-4">
                  {strings.public.about.bot(site.sheikhShortName)}
                </a>
              </>
            ) : connection.dropped ? (
              words.dropped
            ) : (
              words.unlinked
            )}
          </p>
        </div>
        <button
          type="button"
          disabled={busy}
          onClick={linked ? disconnect : connect}
          className="flex min-h-11 shrink-0 items-center rounded-sm text-sm font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60"
        >
          {linked ? words.unlink : words.link}
        </button>
      </div>
      <p role="alert" className="mt-1 text-[13px] text-destructive empty:hidden">
        {error}
      </p>
    </section>
  );
}
