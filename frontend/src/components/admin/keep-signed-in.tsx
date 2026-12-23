"use client";

import * as React from "react";
import { atWork } from "@/lib/identity/keep-signed-in";

/** Keeps the session open while somebody types or presses in the admin area. Shows nothing. */
export function KeepSignedIn() {
  React.useEffect(() => {
    const work = atWork(
      // An answer other than 204 is shown by the next real request, which can say what to do.
      () => void fetch("/api/v1/admin/ping", { credentials: "same-origin", cache: "no-store" }).catch(() => undefined),
      Date.now,
    );
    document.addEventListener("keydown", work);
    document.addEventListener("pointerdown", work);
    return () => {
      document.removeEventListener("keydown", work);
      document.removeEventListener("pointerdown", work);
    };
  }, []);
  return null;
}
