"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { ArrowDown, ArrowUp, Pencil, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { scheduleApi, type ScheduleEntry } from "@/lib/api/schedule";
import { formatFullDate } from "@/lib/formatters/lesson-date";
import { strings } from "@/lib/strings";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { Notice, type NoticeValue } from "./notice";
import { iconButtonClass } from "./panel";
import { ScheduleForm, type SeriesChoice } from "./schedule-form";
import { SettingsCard, SettingsHeader } from "./settings-tabs";
import { useAction } from "./use-action";

const copy = strings.settings.schedule;

/** الجدول (spec 003, D9): the weekly lessons from Saturday to Friday, and the form of one of them. */
export function ScheduleList({ initial, series }: { initial: ScheduleEntry[]; series: SeriesChoice[] }) {
  const router = useRouter();
  const [entries, setEntries] = React.useState(initial);
  const [editing, setEditing] = React.useState<ScheduleEntry | "new" | null>(null);
  const [deleting, setDeleting] = React.useState<ScheduleEntry | null>(null);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();
  const { setDirty, leave, dialog } = useLeaveGuard();

  const addButton = React.useRef<HTMLButtonElement>(null);
  const closed = React.useRef(false);
  React.useEffect(() => {
    // The form took the focus away with it.
    if (editing === null && closed.current) addButton.current?.focus();
    closed.current = false;
  }, [editing]);

  const close = () => {
    closed.current = true;
    setEditing(null);
  };
  const open = (entry: ScheduleEntry | "new") => {
    setNotice(null);
    setEditing(entry);
  };
  /** Changes places with the entry before or after it on the same day. */
  const move = (index: number, by: number) => {
    const ids = entries.map((entry) => entry.id);
    [ids[index], ids[index + by]] = [ids[index + by], ids[index]];
    void action.run(async () => {
      setNotice(null);
      try {
        setEntries(await scheduleApi.order(ids));
      } catch (error) {
        setNotice({ error });
      }
    });
  };
  const saved = (entry: ScheduleEntry) => {
    const known = entries.some(({ id }) => id === entry.id);
    const next = known ? entries.map((old) => (old.id === entry.id ? entry : old)) : [...entries, entry];
    setEntries([...next].sort((a, b) => a.weekday - b.weekday));
    close();
    setNotice({ ok: known ? copy.saved : copy.added });
    // The server's own order, for an entry that went to another day. The entry is stored either way.
    void scheduleApi.list().then(setEntries, () => undefined);
  };

  return (
    <>
      <SettingsHeader
        active="schedule"
        onNavigate={(href) => leave(() => router.push(href))}
        actions={
          editing ? null : (
            <Button ref={addButton} type="button" size="sm" className="text-small" onClick={() => open("new")}>
              {copy.add}
            </Button>
          )
        }
      />
      <Notice value={notice} className="mt-3.5" />
      <div className="mt-[18px] max-w-[760px]">
        {editing ? (
          <ScheduleForm
            entry={editing === "new" ? null : editing}
            series={series}
            onSaved={saved}
            onCancel={() => leave(close)}
            onDirty={setDirty}
          />
        ) : (
          <SettingsCard label={strings.settings.tabs.schedule}>
            <p className="text-small leading-[1.7] text-nav-muted">{copy.intro}</p>
            {entries.length === 0 ? (
              <p className="rounded-[10px] bg-background p-3 text-[13px] text-nav-muted">{copy.empty}</p>
            ) : (
              <ol className="overflow-hidden rounded-[10px] border border-border" data-testid="schedule-entries">
                {entries.map((entry, index) => {
                  const day = strings.public.weekdays[entry.weekday - 1];
                  const name = copy.name(entry.title, day);
                  return (
                    <li key={entry.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-table-line py-2 pe-1 ps-3.5 last:border-b-0">
                      <span className="w-[84px] shrink-0">
                        <span className="block text-small font-semibold">{day}</span>
                        <span className="block text-xs text-muted-foreground">{entry.time_text}</span>
                      </span>
                      <span className="min-w-[140px] flex-1">
                        <span className="block break-words text-small font-semibold leading-snug">{entry.title}</span>
                        {statusOf(entry).map((line) => (
                          <span key={line} className="block break-words text-xs text-muted-foreground">
                            {line}
                          </span>
                        ))}
                      </span>
                      <span className="ms-auto flex">
                        <button
                          type="button"
                          className={iconButtonClass}
                          disabled={action.busy || entries[index - 1]?.weekday !== entry.weekday}
                          aria-label={strings.content.taxonomy.moveUp(name)}
                          onClick={() => move(index, -1)}
                        >
                          <ArrowUp aria-hidden />
                        </button>
                        <button
                          type="button"
                          className={iconButtonClass}
                          disabled={action.busy || entries[index + 1]?.weekday !== entry.weekday}
                          aria-label={strings.content.taxonomy.moveDown(name)}
                          onClick={() => move(index, 1)}
                        >
                          <ArrowDown aria-hidden />
                        </button>
                        <button type="button" className={iconButtonClass} aria-label={copy.editAria(name)} onClick={() => open(entry)}>
                          <Pencil aria-hidden />
                        </button>
                        <button
                          type="button"
                          className={`${iconButtonClass} text-destructive`}
                          aria-label={strings.content.taxonomy.delete(name)}
                          onClick={() => {
                            action.setError(null);
                            setNotice(null);
                            setDeleting(entry);
                          }}
                        >
                          <Trash2 aria-hidden />
                        </button>
                      </span>
                    </li>
                  );
                })}
              </ol>
            )}
          </SettingsCard>
        )}
      </div>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title={strings.content.taxonomy.deleteTitle(deleting?.title ?? "")}
        body={copy.deleteBody}
        confirmLabel={strings.content.delete}
        cancelLabel={strings.content.cancel}
        busy={action.busy}
        error={deleting && action.error ? adminMessage(action.error) : null}
        onConfirm={() =>
          void action.run(async () => {
            if (!deleting) return;
            await scheduleApi.delete(deleting);
            setEntries((list) => list.filter((entry) => entry.id !== deleting.id));
            setDeleting(null);
            setNotice({ ok: copy.deleted });
          })
        }
      />
      {dialog}
    </>
  );
}

/** What the admin should know about an entry at a glance, a line each. */
function statusOf(entry: ScheduleEntry): string[] {
  const lines = [[entry.series?.title, entry.note].filter(Boolean).join(" · ")];
  if (!entry.active) lines.push(copy.inactive);
  else if (entry.series && !entry.series.public) lines.push(copy.seriesNotPublic);
  if (entry.notice && entry.notice_until) {
    const day = formatFullDate(entry.notice_until);
    lines.push(entry.notice_ended ? copy.noticeEnded(day) : entry.cancelled ? copy.cancelledUntil(day) : copy.noticeUntil(day));
  }
  return lines.filter(Boolean);
}
