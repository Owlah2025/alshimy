"use client";

import * as React from "react";
import { Share2 } from "lucide-react";
import { onDemand } from "@/components/common/on-demand";

const ShareSheet = onDemand(() => import("./share-sheet").then((file) => file.ShareSheet));

/**
 * Sharing (FR-035): the device's own share sheet where there is one, else a sheet with copy, WhatsApp and
 * Telegram (D7). `url` is the page's one address, without the filters of the visitor. The button does
 * nothing without JavaScript, so it is not shown then.
 */
export function ShareMenu({ title, url, className, children }: { title: string; url: string; className: string; children: React.ReactNode }) {
  const [open, setOpen] = React.useState(false);
  const button = React.useRef<HTMLButtonElement>(null);

  async function share() {
    if (typeof navigator.share === "function") {
      try {
        await navigator.share({ title, url });
        return;
      } catch (error) {
        // The visitor closed the sheet. Anything else means it did not open, so ours does.
        if (error instanceof DOMException && error.name === "AbortError") return;
      }
    }
    setOpen(true);
  }

  return (
    <>
      <button ref={button} type="button" onClick={() => void share()} aria-haspopup="dialog" className={`${className} no-js:hidden`}>
        <Share2 strokeWidth={1.75} aria-hidden />
        {children}
      </button>
      <ShareSheet open={open} onOpenChange={setOpen} title={title} url={url} button={button} />
    </>
  );
}
