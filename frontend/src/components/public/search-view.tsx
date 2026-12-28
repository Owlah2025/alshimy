"use client";

import { Search as SearchIcon } from "lucide-react";
import { PageMain } from "@/components/public/page-main";
import { SearchError } from "@/components/public/search-error";
import { SearchResults } from "@/components/public/search-results";
import { useSearch } from "@/components/public/use-search";
import { Input } from "@/components/ui/input";
import { publicPath } from "@/lib/api/public-params";
import { searchPublic } from "@/lib/api/search";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";

const words = strings.public.search;

const addressOf = (q: string) => publicPath(["search"], { q });

/** The search page (Search artboard): the title and the field, and the results under them. */
export function SearchView() {
  const { answer, searching, retry, form, field } = useSearch(searchPublic, addressOf);
  const found = answer?.kind === "found" ? answer.found : null;
  const total = found ? found.series.total + found.lessons.total + found.questions.total : 0;
  const outcome = total > 0 ? words.found(countOf(total, "result")) : found ? words.none(found.query) : "";

  return (
    <>
      <header
        className="sticky top-0 z-40 border-b border-border bg-background px-4 py-3 lg:static lg:z-auto lg:mx-auto lg:w-full lg:max-w-[768px] lg:border-0 lg:px-6 lg:pb-0 lg:pt-12"
        data-bar="search"
        data-testid="page-header"
      >
        <form action="/search" {...form}>
          <h1 className="mb-2 text-h2 text-heading lg:mb-4 lg:text-display">
            <label htmlFor="search-field">{strings.layout.items.search}</label>
          </h1>
          <div className="relative">
            <SearchIcon
              className="pointer-events-none absolute start-3.5 top-3.5 size-5 text-muted-foreground"
              strokeWidth={1.75}
              aria-hidden
            />
            <Input id="search-field" placeholder={words.placeholder} aria-describedby="search-hint" className="ps-11" {...field} />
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
          <SearchError answer={answer} onRetry={retry} />
        </div>
      </PageMain>
    </>
  );
}
