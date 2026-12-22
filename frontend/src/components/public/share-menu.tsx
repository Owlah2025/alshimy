"use client";

import * as React from "react";
import { Check, Copy, MessageCircle, Send, Share2 } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@/components/ui/sheet";
import { strings } from "@/lib/strings";

const words = strings.public.share;

const row =
  "flex h-[52px] w-full items-center gap-3.5 rounded-md px-2 text-base font-medium text-foreground hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring [&_svg]:size-5";

type CopyState = "idle" | "copied" | "failed";

/**
 * Sharing (FR-035): the device's own share sheet where there is one, else a sheet with copy, WhatsApp and
 * Telegram (D7). `url` is the page's one address, without the filters of the visitor. The button does
 * nothing without JavaScript, so it is not shown then.
 */
export function ShareMenu({ title, url, className, children }: { title: string; url: string; className: string; children: React.ReactNode }) {
  const [open, setOpen] = React.useState(false);
  const [copy, setCopy] = React.useState<CopyState>("idle");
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
    setCopy("idle");
    setOpen(true);
  }

  async function copyAddress() {
    try {
      // There is no clipboard at all on an address without https.
      await navigator.clipboard.writeText(url);
      setCopy("copied");
    } catch {
      setCopy("failed");
    }
  }

  return (
    <>
      <button ref={button} type="button" onClick={() => void share()} aria-haspopup="dialog" className={`${className} no-js:hidden`}>
        <Share2 strokeWidth={1.75} aria-hidden />
        {children}
      </button>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent
          side="start"
          closeLabel={words.close}
          // The button is not a trigger of the sheet, so the focus is given back by hand.
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            button.current?.focus();
          }}
          data-testid="share-menu"
        >
          <SheetTitle>{words.title}</SheetTitle>
          <SheetDescription>{title}</SheetDescription>
          <div className="-mx-2 mt-3">
            <button
              type="button"
              className={row}
              onClick={() => void copyAddress()}
            >
              {copy === "copied" ? <Check strokeWidth={1.75} aria-hidden /> : <Copy strokeWidth={1.75} aria-hidden />}
              {words.copy}
            </button>
            <a className={row} href={`https://wa.me/?text=${encodeURIComponent(`${title}\n${url}`)}`} target="_blank" rel="noopener noreferrer">
              <MessageCircle strokeWidth={1.75} aria-hidden />
              {words.whatsapp}
            </a>
            <a
              className={row}
              href={`https://t.me/share/url?url=${encodeURIComponent(url)}&text=${encodeURIComponent(title)}`}
              target="_blank"
              rel="noopener noreferrer"
            >
              <Send strokeWidth={1.75} aria-hidden />
              {words.telegram}
            </a>
          </div>
          <p role="status" className="text-sm text-muted-foreground">
            {copy === "copied" ? words.copied : copy === "failed" ? words.copyFailed : null}
          </p>
          {copy === "failed" ? <Input readOnly dir="ltr" value={url} aria-label={words.copy} onFocus={(event) => event.target.select()} /> : null}
        </SheetContent>
      </Sheet>
    </>
  );
}
