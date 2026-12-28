"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { strings } from "@/lib/strings";

const words = strings.public.track;

/** How long «اتنسخ» stands in the place of the button's own word. */
const COPIED_FOR_MS = 3_000;

type Copied = { what: "code" | "link"; done: boolean };

/** The number of the question and its private link, each with a button that copies it (Track artboard). */
export function TrackCode({ code }: { code: string }) {
  const [copied, setCopied] = React.useState<Copied | null>(null);
  React.useEffect(() => {
    if (!copied?.done) return;
    const timer = setTimeout(() => setCopied(null), COPIED_FOR_MS);
    return () => clearTimeout(timer);
  }, [copied]);

  // Without what stands after the #, which is only for the visit after sending.
  const link = () => window.location.origin + window.location.pathname;
  async function copy(what: Copied["what"]) {
    try {
      // There is no clipboard at all on an address without https.
      await navigator.clipboard.writeText(what === "code" ? code : link());
      setCopied({ what, done: true });
    } catch {
      setCopied({ what, done: false });
    }
  }
  const says = (what: Copied["what"], word: string) => (copied?.done && copied.what === what ? words.copied : word);
  const failed = copied && !copied.done ? copied.what : null;

  return (
    <section className="rounded-lg border border-border bg-card p-3.5" data-testid="track-code">
      <div className="flex items-end justify-between gap-3">
        <div>
          <h2 className="font-body text-[13px] font-normal text-muted-foreground">{words.code}</h2>
          <p className="flex items-center gap-1">
            <span className="dir-ltr text-[22px] font-semibold leading-8 text-heading">{code}</span>
            <Button type="button" variant="ghost" size="sm" className="-my-1.5 px-2.5 text-sm" aria-label={says("code", words.copyCodeLong)} onClick={() => void copy("code")}>
              {says("code", words.copyCode)}
            </Button>
          </p>
        </div>
        <Button type="button" variant="secondary" size="sm" onClick={() => void copy("link")}>
          {says("link", words.copyLink)}
        </Button>
      </div>
      <p className="mt-2 text-[13px] leading-[1.75] text-nav-muted">{words.keep}</p>
      <div role="status">
        {copied?.done ? <span className="sr-only">{words.copied}</span> : null}
        {failed ? <p className="mt-2 text-sm">{failed === "code" ? words.copyCodeFailed : strings.public.share.copyFailed}</p> : null}
        {failed === "link" ? <Input readOnly dir="ltr" value={link()} aria-label={words.copyLink} onFocus={(event) => event.target.select()} /> : null}
      </div>
    </section>
  );
}
