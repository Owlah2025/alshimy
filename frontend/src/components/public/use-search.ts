"use client";

import * as React from "react";
import { useSearchParams } from "next/navigation";
import { SEARCH_MAX_LETTERS, SEARCH_MIN_LETTERS, type Answered } from "@/lib/api/search";

/** How long after the last letter the search starts by itself (research R7 of spec 003). */
const PAUSE_MS = 300;

/**
 * A search whose text stands in the address of its page, so that a result opened and left again finds the same
 * list, and a search can be sent to someone. The field writes the address, and the address starts the search.
 * `ask` and `addressOf` stay the same functions while what they search in stays the same.
 */
export function useSearch<T>(ask: (query: string, signal: AbortSignal) => Promise<Answered<T>>, addressOf: (query: string) => string) {
  const query = (useSearchParams().get("q") ?? "").trim();
  const [text, setText] = React.useState(query);
  const [answer, setAnswer] = React.useState<Answered<T> | null>(null);
  const [searching, setSearching] = React.useState(false);
  const [attempt, setAttempt] = React.useState(0);
  const field = React.useRef<HTMLInputElement>(null);
  const written = React.useRef(query);

  const write = React.useCallback(
    (next: string) => {
      if (next.trim() === written.current) return;
      written.current = next.trim();
      window.history.replaceState(null, "", addressOf(written.current));
    },
    [addressOf],
  );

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
    void ask(query, search.signal).then((found) => {
      if (search.signal.aborted) return;
      setAnswer(found);
      setSearching(false);
    });
    return () => search.abort();
  }, [ask, query, attempt]);

  return {
    /** What is searched for, which can be shorter than what the API looks for. */
    query,
    answer,
    searching,
    retry: () => setAttempt((count) => count + 1),
    /** Spread over the form. */
    form: {
      role: "search",
      onSubmit(event: React.FormEvent) {
        event.preventDefault();
        write(text);
        // The keyboard of a phone would stay over the results.
        field.current?.blur();
      },
    },
    /** Spread over the field. */
    field: {
      ref: field,
      type: "search",
      name: "q",
      value: text,
      onChange: (event: React.ChangeEvent<HTMLInputElement>) => setText(event.target.value),
      maxLength: SEARCH_MAX_LETTERS,
      autoComplete: "off",
      enterKeyHint: "search",
    },
  } as const;
}
