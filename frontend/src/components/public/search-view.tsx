"use client";

import * as React from "react";
import { useSearchParams } from "next/navigation";
import { Search as SearchIcon } from "lucide-react";
import { ErrorState } from "@/components/common/error-state";
import { PageMain } from "@/components/public/page-main";
import { SearchResults } from "@/components/public/search-results";
import { Input } from "@/components/ui/input";
import { publicPath } from "@/lib/api/public-params";
import { SEARCH_MIN_LETTERS, searchPublic, type SearchAnswer } from "@/lib/api/search";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";

const words = strings.public.search;

/** How long after the last letter the search starts by itself (research R7). */
const PAUSE_MS = 300;

/** The longest text the API searches for. */
const MAX_LETTERS = 100;

/**
 * The search page (Search artboard): the title and the field, and the results under them. The address
 * holds the text that is searched for, so a result opened and left again finds the same list, and a
 * search can be sent to someone. The field writes the address, and the address starts the search.
 */
export function SearchView() {
  const query = (useSearchParams().get("q") ?? "").trim();
  const [text, setText] = React.useState(query);
  const [answer, setAnswer] = React.useState<SearchAnswer | null>(null);
  const [searching, setSearching] = React.useState(false);
  const [attempt, setAttempt] = React.useState(0);
  const field = React.useRef<HTMLInputElement>(null);
  const written = React.useRef(query);

  const write = React.useCallback((next: string) => {
    if (next.trim() === written.current) return;
    written.current = next.trim();
    window.history.replaceState(null, "", publicPath(["search"], { q: written.current }));
  }, []);

  // Letters typed before the page became interactive are in the field and nowhere else.
  React.useEffect(() => {
    if (field.current) setText(field.current.value);
  }, []);

  React.useEffect(() => {
    const pause = setTimeout(() => write(text), PAUSE_MS);
    return () => clearTimeout(pause);
  }, [text, write]);

  React.useEffect(() => {
    // An address that the field did not write: the menu's own link to an empty search, or "back".
    if (query !== written.current) {
      written.current = query;
      setText(query);
    }
  }, [query]);

  React.useEffect(() => {
    if (query.length < SEARCH_MIN_LETTERS) {
      setAnswer(null);
      setSearching(false);
      return;
    }
    const search = new AbortController();
    setSearching(true);
    void searchPublic(query, search.signal).then((found) => {
      if (search.signal.aborted) return;
      setAnswer(found);
      setSearching(false);
    });
    return () => search.abort();
  }, [query, attempt]);

  const found = answer?.kind === "found" ? answer.search : null;
  const total = found ? found.series.total + found.lessons.total : 0;
  const outcome = total > 0 ? words.found(countOf(total, "result")) : found ? words.none(found.query) : "";
  const retry = () => setAttempt((count) => count + 1);

  return (
    <>
      <header
        className="sticky top-0 z-40 border-b border-border bg-background px-4 py-3 lg:static lg:z-auto lg:mx-auto lg:w-full lg:max-w-[768px] lg:border-0 lg:px-6 lg:pb-0 lg:pt-12"
        data-bar="search"
        data-testid="page-header"
      >
        <form
          role="search"
          action="/search"
          onSubmit={(event) => {
            event.preventDefault();
            write(text);
            // The keyboard of a phone would stay over the results.
            field.current?.blur();
          }}
        >
          <h1 className="mb-2 text-h2 text-heading lg:mb-4 lg:text-display">
            <label htmlFor="search-field">{strings.layout.items.search}</label>
          </h1>
          <div className="relative">
            <SearchIcon
              className="pointer-events-none absolute start-3.5 top-3.5 size-5 text-muted-foreground"
              strokeWidth={1.75}
              aria-hidden
            />
            <Input
              ref={field}
              id="search-field"
              type="search"
              name="q"
              value={text}
              onChange={(event) => setText(event.target.value)}
              maxLength={MAX_LETTERS}
              placeholder={words.placeholder}
              aria-describedby="search-hint"
              autoComplete="off"
              enterKeyHint="search"
              className="ps-11"
            />
          </div>
          <p id="search-hint" className="mt-2 text-xs text-muted-foreground">
            {words.hint}
          </p>
        </form>
      </header>
      <PageMain className="pt-2 lg:max-w-[768px] lg:pt-2">
        <noscript>
          <p className="py-6 text-sm text-muted-foreground">{words.noScript}</p>
        </noscript>
        <p role="status" className={searching && !answer ? "py-6 text-sm text-muted-foreground" : "sr-only"}>
          {searching ? words.searching : outcome}
        </p>
        <div aria-busy={searching}>
          {found ? <SearchResults search={found} /> : null}
          {answer?.kind === "limited" || answer?.kind === "failed" ? (
            <ErrorState
              className="mt-3.5"
              title={words[answer.kind]}
              detail={answer.kind === "limited" ? words.limitedBody : strings.public.error.body}
              retryLabel={strings.public.error.retry}
              onRetry={retry}
              testID="search-error"
            />
          ) : null}
        </div>
      </PageMain>
    </>
  );
}
