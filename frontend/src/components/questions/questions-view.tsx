"use client";

import * as React from "react";
import Link from "next/link";
import { EmptyState } from "@/components/common/empty-state";
import { FilterChips } from "@/components/public/filter-chips";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { otherPages, Pager } from "@/components/public/pager";
import { SearchError } from "@/components/public/search-error";
import { useSearch } from "@/components/public/use-search";
import { QuestionItems } from "@/components/questions/question-items";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { publicPath } from "@/lib/api/public-params";
import type { QuestionList } from "@/lib/api/public-types";
import { searchQuestions } from "@/lib/api/search";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";

const words = strings.public.answers;
const { categories: categoriesLabel, all } = strings.public.library;
const search = strings.public.search;

/** The number of a page in an address: the first is the list's own address. */
const pageIn = (page: number) => (page === 1 ? "" : page);

/**
 * `/qa` (QA artboard). The list comes with the page and stands in its address with its علم; the search asks from the
 * browser, inside the same علم, and what it finds takes the place of the list until the field is empty again.
 */
export function QuestionsView({ list, category, today }: { list: QuestionList; category: string; today: string }) {
  const ask = React.useCallback((query: string, signal: AbortSignal) => searchQuestions(query, category, signal), [category]);
  const addressOf = React.useCallback((q: string) => publicPath(["qa"], { category, page: pageIn(list.page), q }), [category, list.page]);
  const { query, answer, searching, retry, form, field } = useSearch(ask, addressOf);
  const found = answer?.kind === "found" ? answer.found : null;
  const outcome = found === null ? "" : found.total > 0 ? search.found(countOf(found.total, "question")) : words.none;
  const chips = [{ name: all, slug: "" }, ...list.categories].map(({ name, slug }) => ({
    label: name,
    href: publicPath(["qa"], { category: slug, q: query }),
    active: slug === category,
  }));

  return (
    <>
      <PageHeader title={strings.layout.items.qa} narrow link={{ href: "/ask", label: words.ask, filled: true }}>
        <form action="/qa" className="px-4 pb-3 lg:mt-4 lg:px-0 lg:pb-0" {...form}>
          <label htmlFor="questions-field" className="sr-only">
            {words.search}
          </label>
          <Input id="questions-field" placeholder={words.placeholder} controlSize="sm" className="text-base" {...field} />
        </form>
      </PageHeader>
      <PageMain className="lg:max-w-[768px]">
        {list.categories.length > 0 ? <FilterChips wide label={categoriesLabel} chips={chips} /> : null}
        <noscript>
          <p className="py-3 text-sm text-muted-foreground">{search.noScript}</p>
        </noscript>
        <p role="status" className={searching && !answer ? "py-3 text-sm text-muted-foreground" : "sr-only"}>
          {searching ? search.searching : outcome}
        </p>
        <div aria-busy={searching}>
          {found ? <Found {...found} today={today} /> : answer ? <SearchError answer={answer} onRetry={retry} /> : <Listed list={list} category={category} today={today} />}
        </div>
      </PageMain>
    </>
  );
}

type Lines = Pick<QuestionList, "total" | "data"> & { today: string };

/** Another list begins with its own first question open. */
const Items = ({ data, today }: Omit<Lines, "total">) => <QuestionItems key={data.map(({ number }) => number).join()} questions={data} today={today} />;

function Found({ total, data, today }: Lines) {
  if (total === 0) return <EmptyState className="mt-3" headingLevel={2} title={words.none} />;
  return (
    <>
      <Items data={data} today={today} />
      {total > data.length ? <p className="mt-2 text-caption text-muted-foreground">{search.first(countOf(data.length, "question"))}</p> : null}
    </>
  );
}

function Listed({ list, category, today }: { list: QuestionList; category: string; today: string }) {
  if (list.total === 0) {
    return (
      <EmptyState
        className="mt-3"
        headingLevel={2}
        title={category ? words.noMatch : words.empty}
        action={
          <Button asChild variant="secondary" size="sm">
            {category ? <Link href="/qa">{words.showAll}</Link> : <Link href="/ask">{strings.layout.askSheikh}</Link>}
          </Button>
        }
      />
    );
  }
  return (
    <>
      <Items data={list.data} today={today} />
      <Pager
        label={words.morePages}
        pages={otherPages(list, (page, from, to) => ({ label: words.range(from, to), href: publicPath(["qa"], { category, page }) }))}
      />
    </>
  );
}
