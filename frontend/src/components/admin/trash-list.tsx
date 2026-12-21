"use client";

import * as React from "react";
import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { contentApi, type TrashEntry } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { Notice, type NoticeValue } from "./notice";
import { AdminTable, Cell, RowHead } from "./table";
import { useAction } from "./use-action";

const copy = strings.content.trash;

/** What was deleted in the last 30 days, with «استرجاع» (BR-G5; not drawn in the prototype). */
export function TrashList({ initial }: { initial: TrashEntry[] }) {
  const [entries, setEntries] = React.useState(initial);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();

  const restore = (entry: TrashEntry) =>
    void action.run(async () => {
      setNotice(null);
      try {
        await (entry.kind === "series" ? contentApi.restoreSeries(entry) : contentApi.restoreItem(entry));
        setEntries((list) => list.filter((row) => row.id !== entry.id));
        setNotice({ ok: copy.restored(entry.title) });
      } catch (error) {
        setNotice({ error });
      }
    });

  return (
    <div className="mt-5 flex flex-col gap-3.5">
      <p className="text-small text-muted-foreground">{copy.note}</p>
      <Notice value={notice} />
      {entries.length === 0 ? (
        <EmptyState headingLevel={2} title={copy.empty} description={copy.emptyBody} />
      ) : (
        <AdminTable
          caption={copy.caption}
          testID="trash-table"
          minWidth="min-w-[680px]"
          columns={[
            { label: copy.columns.title, className: "w-[40%]" },
            { label: copy.columns.kind, className: "w-[14%]" },
            { label: copy.columns.by, className: "w-[18%]" },
            { label: copy.columns.left, className: "w-[10%]" },
            { label: copy.columns.action, className: "w-[18%]" },
          ]}
        >
          {entries.map((entry) => (
            <tr key={entry.id}>
              <RowHead>
                {entry.title}
                {entry.kind === "series" && entry.lesson_count > 0 ? (
                  <span className="block text-xs font-normal text-muted-foreground">{copy.withLessons(entry.lesson_count)}</span>
                ) : null}
                {entry.kind === "lesson" ? (
                  <span className="block text-xs font-normal text-muted-foreground">
                    {copy.lessonOf(entry.number, entry.series_title ?? "")}
                  </span>
                ) : null}
              </RowHead>
              <Cell>{copy.kinds[entry.kind]}</Cell>
              <Cell className="break-words">{entry.deleted_by_name}</Cell>
              <Cell>{copy.days(entry.days_left)}</Cell>
              <Cell>
                <Button type="button" variant="secondary" size="sm" disabled={action.busy} aria-label={copy.restoreAria(entry.title)} onClick={() => restore(entry)}>
                  {copy.restore}
                </Button>
              </Cell>
            </tr>
          ))}
        </AdminTable>
      )}
    </div>
  );
}
