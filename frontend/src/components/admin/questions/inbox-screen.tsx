"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Search } from "lucide-react";
import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { questionsApi, type Inbox } from "@/lib/api/admin-questions";
import { countOf } from "@/lib/formatters/count";
import { closable, inboxHref, type InboxView } from "@/lib/questions/inbox";
import { strings } from "@/lib/strings";
import { useAskAttention } from "../attention";
import { Notice, type NoticeValue } from "../notice";
import { Pager } from "../pager";
import { textButtonClass } from "../panel";
import { useAction } from "../use-action";
import { useNow } from "../use-now";
import { CloseDialog } from "./close-dialog";
import { QuestionLine } from "./question-line";

const words = strings.inbox;

/**
 * The list of one part of the inbox (D12), with search, علم and closing many. A search goes over all parts; its words
 * are kept here only, because the words of a private question do not belong into an address (FR-039).
 */
export function InboxScreen({ view, inbox, categories }: { view: InboxView; inbox: Inbox; categories: { id: string; name: string }[] }) {
  const router = useRouter();
  const now = useNow(30_000);
  const askAttention = useAskAttention();
  const heading = React.useRef<HTMLHeadingElement>(null);
  const [found, setFound] = React.useState<{ q: string; inbox: Inbox } | null>(null);
  const [chosen, setChosen] = React.useState<ReadonlySet<string> | null>(null);
  const [closing, setClosing] = React.useState(false);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const searching = useAction();

  const { data: rows, total, page, page_size: pageSize } = found?.inbox ?? inbox;
  const open = rows.filter(closable);
  const toClose = open.filter(({ id }) => chosen?.has(id));

  const search = (q: string, wanted: number, category = view.category) =>
    void searching.run(async () => {
      try {
        setFound({ q, inbox: await questionsApi.search(q, category ?? null, wanted) });
      } catch (error) {
        setNotice({ error });
      }
    });

  const chooseCategory = (category: string) => {
    setChosen(null);
    if (found) search(found.q, 1, category || undefined);
    router.replace(inboxHref({ tab: view.tab, category: category || undefined }), { scroll: false });
  };
  const closed = (said: string) => {
    setChosen(null);
    setNotice({ ok: said });
    heading.current?.focus();
    askAttention();
    router.refresh();
    if (found) search(found.q, found.inbox.page);
  };

  return (
    <>
      <form
        role="search"
        aria-label={words.searchAria}
        aria-busy={searching.busy}
        className="mt-4 flex flex-wrap items-end gap-2.5"
        onSubmit={(event) => {
          event.preventDefault();
          const q = String(new FormData(event.currentTarget).get("q") ?? "").trim();
          setNotice(null);
          setChosen(null);
          if (q === "") setFound(null);
          else search(q, 1);
        }}
      >
        <div className="flex min-w-0 flex-[1_1_240px] items-end gap-2">
          <Input name="q" type="search" controlSize="sm" maxLength={100} autoComplete="off" aria-label={words.search} placeholder={words.search} />
          <Button type="submit" variant="secondary" size="icon" aria-label={strings.content.list.searchButton} className="shrink-0 border-input bg-card">
            <Search aria-hidden />
          </Button>
        </div>
        <label className="flex min-w-0 flex-[0_1_180px] flex-col gap-1 text-[13px] font-semibold text-nav-muted">
          {strings.content.category}
          <Select controlSize="sm" value={view.category ?? ""} onChange={(event) => chooseCategory(event.target.value)}>
            <option value="">{strings.content.all}</option>
            {categories.map(({ id, name }) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </Select>
        </label>
      </form>

      <Notice value={notice} className="mt-4" />

      <div className="mt-3 flex min-h-11 flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <h2 ref={heading} tabIndex={-1} role={found ? "status" : undefined} className="font-body text-small font-semibold text-nav-muted focus:outline-none">
          {found ? words.found(countOf(total, "question")) : countOf(total, "question")}
        </h2>
        <span className="flex flex-wrap items-center gap-2">
          {found ? (
            <button
              type="button"
              className={textButtonClass}
              onClick={(event) => {
                setFound(null);
                setChosen(null);
                event.currentTarget.closest("main")?.querySelector<HTMLInputElement>("input[name=q]")?.focus();
              }}
            >
              {words.clearSearch}
            </button>
          ) : null}
          {open.length === 0 ? null : chosen === null ? (
            <button type="button" className={textButtonClass} onClick={() => setChosen(new Set())}>
              {words.choose}
            </button>
          ) : (
            <>
              <button type="button" className={textButtonClass} onClick={() => setChosen(null)}>
                {strings.content.cancel}
              </button>
              <Button type="button" variant="destructive" size="sm" className="text-small" disabled={toClose.length === 0} onClick={() => setClosing(true)}>
                {toClose.length === 0 ? words.closeNone : words.close(countOf(toClose.length, "question"))}
              </Button>
            </>
          )}
        </span>
      </div>

      {rows.length === 0 ? (
        <EmptyState density="compact" headingLevel={3} className="mt-1" {...nothing(found !== null, view)} />
      ) : (
        <ul aria-label={words.list} data-testid="questions" className="mt-1 overflow-hidden rounded-lg border border-border bg-card">
          {rows.map((question) => (
            <QuestionLine
              key={question.id}
              question={question}
              now={now}
              withState={found !== null}
              choose={
                chosen !== null && closable(question)
                  ? {
                      on: chosen.has(question.id),
                      onChange: (on) => {
                        const next = new Set(chosen);
                        if (on) next.add(question.id);
                        else next.delete(question.id);
                        setChosen(next);
                      },
                    }
                  : null
              }
            />
          ))}
        </ul>
      )}

      <Pager
        page={page}
        pages={Math.max(1, Math.ceil(total / pageSize))}
        label={strings.content.item.pages}
        {...(found ? { onPage: (wanted: number) => search(found.q, wanted) } : { hrefOf: (wanted: number) => inboxHref({ ...view, page: wanted }) })}
      />
      <CloseDialog questions={toClose} open={closing} onOpenChange={setClosing} onClosed={closed} />
    </>
  );
}

function nothing(searched: boolean, { tab, category }: InboxView): { title: string; description?: string } {
  if (searched) return { title: words.noMatch, description: words.noMatchBody };
  if (category) return { title: words.emptyCategory };
  return { title: words.empty[tab].title, description: words.empty[tab].body };
}
