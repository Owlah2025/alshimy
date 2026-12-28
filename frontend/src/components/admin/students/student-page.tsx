"use client";

import Link from "next/link";
import * as React from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { StudentAccount } from "@/lib/api/admin-students";
import { formatCairoDate } from "@/lib/formatters/date";
import { strings } from "@/lib/strings";
import { Notice, type NoticeValue } from "../notice";
import { PageHeader } from "../page-header";
import { Panel, textButtonClass } from "../panel";
import { AttemptLine } from "./attempt-line";
import { DeleteStudent } from "./delete-student";
import { StateWindows } from "./state-windows";
import { StudentName } from "./student-name";

const words = strings.students;

/** One student for the admins (D25; US10): the account, its exams, and what an admin can change. */
export function StudentPage({ initial }: { initial: StudentAccount }) {
  const [student, setStudent] = React.useState(initial);
  const [editing, setEditing] = React.useState(false);
  const [asking, setAsking] = React.useState(false);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const edit = React.useRef<HTMLButtonElement>(null);
  const { name, email, state, created_at, name_locked, telegram, exams } = student;
  const active = state === "active";

  const endEditing = () => {
    setEditing(false);
    // The button comes back in the place of the form.
    requestAnimationFrame(() => edit.current?.focus());
  };
  return (
    <div className="max-w-[760px]">
      <PageHeader
        crumb={
          <>
            <Link href="/admin/settings" className="text-primary hover:underline">
              {strings.settings.title}
            </Link>{" "}
            ‹{" "}
            <Link href="/admin/settings?tab=students" className="text-primary hover:underline">
              {words.title}
            </Link>
          </>
        }
        title={name}
        actions={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              className={active ? "text-small text-destructive" : "text-small"}
              onClick={() => {
                setNotice(null);
                setAsking(true);
              }}
            >
              {active ? words.suspend : words.reinstate}
            </Button>
            <DeleteStudent student={student} />
          </>
        }
      >
        <Badge size="sm" variant={active ? "completed" : "failed"} data-testid="student-state">
          {words.states[state]}
        </Badge>
      </PageHeader>
      <Notice value={notice} className="mt-4" />

      <div className="mt-[22px] flex flex-col gap-5">
        <Panel title={words.account} testID="student-account">
          {editing ? (
            <StudentName
              student={student}
              onCancel={endEditing}
              onSaved={(next) => {
                setStudent(next);
                setNotice({ ok: words.renamed });
                endEditing();
              }}
            />
          ) : (
            <div className="flex flex-wrap items-center justify-between gap-x-3">
              <p className="min-w-0 break-words font-display text-[21px] font-bold leading-[1.5] text-heading">{name}</p>
              <button
                ref={edit}
                type="button"
                className={textButtonClass}
                aria-label={words.editAria}
                onClick={() => {
                  setNotice(null);
                  setEditing(true);
                }}
              >
                {words.edit}
              </button>
            </div>
          )}
          {name_locked ? <p className="rounded-md bg-badge-ongoing px-3 py-2 text-[13px] leading-[1.7] text-badge-ongoing-foreground">{words.locked}</p> : null}
          <dl className="flex flex-col gap-1.5 text-small">
            <Fact label={words.email}>
              <bdi dir="ltr" className="break-all">
                {email}
              </bdi>
            </Fact>
            <Fact label={words.joined}>{formatCairoDate(created_at)}</Fact>
            <Fact label={words.telegram}>{telegram ? words.telegramOn : words.telegramOff}</Fact>
          </dl>
        </Panel>

        <Panel title={words.exams} testID="student-exams">
          {exams.length === 0 ? (
            <p className="text-small text-muted-foreground">{words.noExams}</p>
          ) : (
            exams.map(({ series, attempts }) => (
              <section key={attempts[0]?.id ?? series.title} aria-label={series.title} className="overflow-hidden rounded-[10px] border border-border">
                <h3 className="border-b border-table-line bg-background px-3.5 py-2.5 font-body text-[15px] font-semibold text-heading">{series.title}</h3>
                <ul>
                  {attempts.map((attempt) => (
                    <AttemptLine key={attempt.id} attempt={attempt} />
                  ))}
                </ul>
              </section>
            ))
          )}
        </Panel>
      </div>
      <StateWindows
        student={student}
        open={asking}
        onClose={() => setAsking(false)}
        onDone={(next) => {
          setStudent(next);
          setNotice({ ok: next.state === "suspended" ? words.suspended : words.reinstated });
          setAsking(false);
        }}
      />
    </div>
  );
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-wrap gap-x-2">
      <dt className="font-semibold text-nav-muted">{label}:</dt>
      <dd className="min-w-0">{children}</dd>
    </div>
  );
}
