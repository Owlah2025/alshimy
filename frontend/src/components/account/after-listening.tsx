"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { accountListening } from "@/lib/player/account-listening";

/**
 * The server draws «أكمل الاستماع» before this device has handed over what it heard, as after signing in for the first time.
 * So the page is read once more when that has arrived. Once is enough: a lesson that plays on beside it sends its place all the time.
 */
export function AfterListening() {
  const router = useRouter();
  React.useEffect(() => {
    const off = accountListening.onSent(() => {
      off();
      router.refresh();
    });
    return off;
  }, [router]);
  return null;
}
