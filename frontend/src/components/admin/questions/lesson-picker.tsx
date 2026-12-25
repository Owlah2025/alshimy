"use client";

import * as React from "react";
import { Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@/components/ui/sheet";
import { questionsApi } from "@/lib/api/admin-questions";
import type { LatestRow } from "@/lib/api/public-types";
import { countOf } from "@/lib/formatters/count";
import { formatDuration } from "@/lib/formatters/size";
import type { LinkedItem } from "@/lib/questions/desk";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";

const words = strings.desk.picker;

/**
 * «اربط بدرس»: the search of the site in a panel from below. It finds what a visitor finds, because only a public lesson
 * can be linked (FR-012). The focus goes back to the button that opened it.
 */
export function LessonPicker({ open, onOpenChange, onChoose }: { open: boolean; onOpenChange: (open: boolean) => void; onChoose: (lesson: LinkedItem) => void }) {
  const opener = React.useRef<HTMLElement | null>(null);
  const [found, setFound] = React.useState<LatestRow[] | null>(null);
  const { busy, error, setError, run } = useAction();
  React.useEffect(() => {
    if (!open) return;
    setFound(null);
    setError(null);
  }, [open, setError]);

  const search = (q: string) =>
    void run(async () => {
      const lessons = await questionsApi.lessons(q);
      if (lessons === null) throw new Error("the search did not answer");
      setFound(lessons);
    });

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="bottom"
        closeLabel={words.close}
        data-testid="lesson-picker"
        onOpenAutoFocus={() => (opener.current = document.activeElement as HTMLElement | null)}
        onCloseAutoFocus={(event) => {
          if (!opener.current?.isConnected) return;
          event.preventDefault();
          opener.current.focus();
        }}
      >
        <SheetTitle>{words.title}</SheetTitle>
        <SheetDescription>{words.description}</SheetDescription>
        <form
          role="search"
          aria-label={words.search}
          aria-busy={busy}
          className="mt-2 flex items-center gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            // The panel stands inside the form of the answer for React, and a search must not send that.
            event.stopPropagation();
            const q = String(new FormData(event.currentTarget).get("lesson") ?? "").trim();
            if (q !== "") search(q);
          }}
        >
          <Input name="lesson" type="search" controlSize="sm" maxLength={100} autoComplete="off" aria-label={words.search} placeholder={words.search} />
          <Button type="submit" variant="secondary" size="icon" aria-label={strings.content.list.searchButton} className="shrink-0 border-input bg-card">
            <Search aria-hidden />
          </Button>
        </form>
        <p role="status" className="min-h-6 text-small text-muted-foreground">
          {error ? words.failed : found === null ? null : found.length === 0 ? words.nothing : words.found(countOf(found.length, "lesson"))}
        </p>
        {found && found.length > 0 ? (
          <ul className="min-h-0 overflow-y-auto rounded-lg border border-border bg-card">
            {found.map((lesson) => (
              <li key={lesson.id} className="border-b border-table-line last:border-b-0">
                <button
                  type="button"
                  className="flex min-h-11 w-full flex-col px-3.5 py-2.5 text-start hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                  onClick={() => {
                    onChoose({
                      id: lesson.id,
                      title: lesson.title,
                      series: lesson.series?.title ?? null,
                      duration: lesson.duration_sec,
                      public: true,
                    });
                    onOpenChange(false);
                  }}
                >
                  <span className="text-[15px] font-medium">{lesson.title}</span>
                  <span className="text-xs text-muted-foreground">
                    {[lesson.series?.title, lesson.duration_sec === null ? null : formatDuration(lesson.duration_sec)].filter(Boolean).join(" · ")}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}
