"use client";

import * as React from "react";
import Link from "next/link";
import { ChevronLeft, Search } from "lucide-react";
import { EmptyState } from "@/components/common/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { studentsApi, type StudentLine, type StudentLines, type StudentState } from "@/lib/api/admin-students";
import { formatCairoDate } from "@/lib/formatters/date";
import { strings } from "@/lib/strings";
import { Notice } from "../notice";
import { Pager } from "../pager";
import { textButtonClass } from "../panel";
import { useAction } from "../use-action";

const words = strings.students;

type Asked = { q: string; state: StudentState | null; page: number };
const NEWEST: Asked = { q: "", state: null, page: 1 };

/**
 * «الطلاب» (D25): the newest accounts, and a search in every spelling of a name or by an address. What was looked for is kept
 * here only, because names and addresses do not belong into the address of a page (FR-046).
 */
export function StudentsScreen() {
  const [asked, setAsked] = React.useState(NEWEST);
  const [list, setList] = React.useState<StudentLines | null>(null);
  const field = React.useRef<HTMLInputElement>(null);
  const { run, busy, error } = useAction();
  const load = React.useCallback(
    (wanted: Asked) =>
      void run(async () => {
        setList(await studentsApi.search(wanted.q, wanted.state, wanted.page));
        setAsked(wanted);
      }),
    [run],
  );
  React.useEffect(() => load(NEWEST), [load]);

  const narrowed = asked.q !== "" || asked.state !== null;
  return (
    <>
      <form
        role="search"
        aria-label={words.searchAria}
        aria-busy={busy}
        className="flex flex-wrap items-end gap-2.5"
        onSubmit={(event) => {
          event.preventDefault();
          load({ ...asked, q: (field.current?.value ?? "").trim(), page: 1 });
        }}
      >
        <div className="flex min-w-0 flex-[1_1_240px] items-end gap-2">
          <Input ref={field} name="q" type="search" controlSize="sm" maxLength={100} autoComplete="off" aria-label={words.search} placeholder={words.search} />
          <Button type="submit" variant="secondary" size="icon" aria-label={strings.content.list.searchButton} className="shrink-0 border-input bg-card">
            <Search aria-hidden />
          </Button>
        </div>
        <label className="flex min-w-0 flex-[0_1_160px] flex-col gap-1 text-[13px] font-semibold text-nav-muted">
          {words.state}
          <Select controlSize="sm" value={asked.state ?? ""} onChange={(event) => load({ ...asked, state: (event.target.value || null) as StudentState | null, page: 1 })}>
            <option value="">{strings.content.all}</option>
            {(["active", "suspended"] as const).map((state) => (
              <option key={state} value={state}>
                {words.states[state]}
              </option>
            ))}
          </Select>
        </label>
      </form>
      <Notice value={error ? { error } : null} className="mt-4" />
      {list === null ? (
        <p className="mt-4 text-small text-muted-foreground" role="status">
          {error ? null : words.loading}
        </p>
      ) : (
        <>
          <div className="mt-3 flex min-h-11 flex-wrap items-center justify-between gap-x-3">
            <h2 role="status" className="font-body text-small font-semibold text-nav-muted">
              {(narrowed ? words.found : words.count)(list.total)}
            </h2>
            {narrowed ? (
              <button
                type="button"
                className={textButtonClass}
                onClick={() => {
                  if (field.current) field.current.value = "";
                  field.current?.focus();
                  load(NEWEST);
                }}
              >
                {words.clearSearch}
              </button>
            ) : null}
          </div>
          {list.data.length === 0 ? (
            <EmptyState
              density="compact"
              headingLevel={3}
              className="mt-1"
              title={narrowed ? words.noMatch : words.empty}
              description={narrowed ? words.noMatchBody : words.emptyBody}
            />
          ) : (
            <ul aria-label={words.list} data-testid="students" className="mt-1 overflow-hidden rounded-lg border border-border bg-card">
              {list.data.map((student) => (
                <Line key={student.id} student={student} />
              ))}
            </ul>
          )}
          <Pager page={list.page} pages={Math.ceil(list.total / list.page_size)} label={words.pages} onPage={(page) => load({ ...asked, page })} />
        </>
      )}
    </>
  );
}

function Line({ student: { id, name, email, state, created_at, attempts } }: { student: StudentLine }) {
  return (
    <li className="border-b border-table-line last:border-b-0">
      <Link
        href={`/admin/students/${id}`}
        className="flex items-center gap-3 px-3.5 py-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      >
        <span className="min-w-0 flex-1">
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className="break-words text-[15px] font-semibold text-foreground">{name}</span>
            {state === "suspended" ? (
              <Badge size="sm" variant="failed">
                {words.states.suspended}
              </Badge>
            ) : null}
          </span>
          <bdi dir="ltr" className="block break-all text-end text-[13px] text-muted-foreground">
            {email}
          </bdi>
          <span className="block text-xs leading-[1.8] text-muted-foreground">
            {words.since(formatCairoDate(created_at))} · {words.attempts(attempts)}
          </span>
        </span>
        <ChevronLeft className="size-4 shrink-0 text-chevron" strokeWidth={2} aria-hidden />
      </Link>
    </li>
  );
}
