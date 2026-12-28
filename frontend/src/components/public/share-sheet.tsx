"use client";

import * as React from "react";
import { Check, Copy, MessageCircle, Send } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@/components/ui/sheet";
import { strings } from "@/lib/strings";

const words = strings.public.share;

const row =
  "flex h-[52px] w-full items-center gap-3.5 rounded-md px-2 text-base font-medium text-foreground hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring [&_svg]:size-5";

type CopyState = "idle" | "copied" | "failed";

/** Copy, WhatsApp and Telegram (D7), where the device has no share sheet of its own. */
export function ShareSheet({
  open,
  onOpenChange,
  title,
  url,
  button,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  url: string;
  button: React.RefObject<HTMLButtonElement>;
}) {
  const [copy, setCopy] = React.useState<CopyState>("idle");
  React.useEffect(() => {
    if (open) setCopy("idle");
  }, [open]);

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
    <Sheet open={open} onOpenChange={onOpenChange}>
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
  );
}
