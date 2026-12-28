"use client";

import * as React from "react";
import { usePathname } from "next/navigation";
import { accountMark, onLeavingAccount } from "@/lib/identity/account-mark";
import { subscribeToSession } from "@/lib/identity/session";
import { accountListening } from "@/lib/player/account-listening";
import { listening } from "@/lib/player/listening-store";

/**
 * Keeps the listening of a signed-in student in their account (spec 007, FR-013 to FR-015). Without an account it only
 * waits, and sends nothing. It is called after the player's own hooks, so that a place is written before it is sent.
 */
export function useAccountListening({ running, close, goOn }: {
  running: boolean;
  /** The account ends: the player lets go of what it holds. */
  close: () => void;
  /** The places of the account came in: a lesson that is paused here can have gone on elsewhere. */
  goOn: () => void;
}): void {
  const player = React.useRef({ close, goOn });
  React.useEffect(() => {
    player.current = { close, goOn };
  });

  React.useEffect(() => {
    accountListening.start();
    let mark = accountMark();
    // Somebody signed in or out: here, or in another tab, or while this page stood in the browser's memory.
    const look = () => {
      listening.announce();
      if (accountMark() === mark) return;
      mark = accountMark();
      accountListening.start();
    };
    const seen = () => (document.visibilityState === "hidden" ? accountListening.away() : accountListening.look());
    const leave = () => accountListening.away();
    const offs = [
      subscribeToSession(look),
      listening.onFetched(() => player.current.goOn()),
      onLeavingAccount((elsewhere) => {
        player.current.close();
        if (!elsewhere) return accountListening.finish();
      }),
    ];
    window.addEventListener("storage", look);
    window.addEventListener("pageshow", look);
    window.addEventListener("pagehide", leave);
    document.addEventListener("visibilitychange", seen);
    return () => {
      offs.forEach((off) => off());
      window.removeEventListener("storage", look);
      window.removeEventListener("pageshow", look);
      window.removeEventListener("pagehide", leave);
      document.removeEventListener("visibilitychange", seen);
    };
  }, []);

  React.useEffect(() => {
    if (!running) accountListening.soon();
  }, [running]);
  const page = usePathname();
  React.useEffect(() => accountListening.look(), [page]);
}
