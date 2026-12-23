import Link from "next/link";
import { EmptyState } from "@/components/common/empty-state";
import { Badge } from "@/components/ui/badge";
import type { Item, Series } from "@/lib/api/content";
import { videoLength } from "@/lib/formatters/count";
import { formatDate } from "@/lib/formatters/date";
import { strings } from "@/lib/strings";
import { StateLabel, WithReview } from "./state-label";
import { AdminTable, Cell, RowHead, rowActionClass } from "./table";

const copy = strings.content.list;

/** The series list (AdminImport table pattern; not drawn in the prototype). */
export function SeriesTable({ series, filtered }: { series: Series[]; filtered: boolean }) {
  if (series.length === 0) {
    return (
      <EmptyState
        headingLevel={2}
        title={filtered ? copy.noMatch : copy.empty}
        description={filtered ? copy.noMatchBody : copy.emptyBody}
      />
    );
  }
  return (
    <AdminTable
      caption={copy.caption}
      testID="series-table"
      minWidth="min-w-[760px]"
      columns={[
        { label: copy.columns.title, className: "w-[34%]" },
        { label: copy.columns.category, className: "w-[14%]" },
        { label: copy.columns.status, className: "w-[11%]" },
        { label: copy.columns.state, className: "w-[10%]" },
        { label: copy.columns.lessons, className: "w-[14%]" },
        { label: copy.columns.last, className: "w-[17%]" },
      ]}
    >
      {series.map((row) => (
        <tr key={row.id}>
          <RowHead>
            {/* The number waits for the answer to the question in the editor. */}
            <WithReview needed={row.missing_held || row.needs_review > 0} count={row.missing_held ? undefined : row.needs_review}>
              <Link href={`/admin/series/${row.id}`} className={rowActionClass}>
                {row.title}
              </Link>
            </WithReview>
          </RowHead>
          <Cell>{row.category_name}</Cell>
          <Cell>
            <Badge size="sm" variant={row.status}>
              {strings.content.status[row.status]}
            </Badge>
          </Cell>
          <Cell>
            <StateLabel state={row.state} />
          </Cell>
          <Cell>{row.lesson_count === 0 ? strings.content.none : copy.lessons(row.published_lesson_count, row.lesson_count)}</Cell>
          <Cell>{row.last_lesson_on ? formatDate(row.last_lesson_on) : strings.content.none}</Cell>
        </tr>
      ))}
    </AdminTable>
  );
}

const itemCopy = strings.content.item;

/** The standalone items, newest first (AdminImport table pattern; not drawn in the prototype). */
export function ItemsTable({ items, filtered }: { items: Item[]; filtered: boolean }) {
  if (items.length === 0) {
    return (
      <EmptyState
        headingLevel={2}
        title={filtered ? itemCopy.noMatch : itemCopy.empty}
        description={filtered ? itemCopy.noMatchBody : itemCopy.emptyBody}
      />
    );
  }
  return (
    <AdminTable
      caption={itemCopy.caption}
      testID="items-table"
      minWidth="min-w-[760px]"
      columns={[
        { label: itemCopy.columns.title, className: "w-[34%]" },
        { label: itemCopy.columns.type, className: "w-[12%]" },
        { label: itemCopy.columns.category, className: "w-[12%]" },
        { label: itemCopy.columns.date, className: "w-[15%]" },
        { label: itemCopy.columns.media, className: "w-[17%]" },
        { label: itemCopy.columns.state, className: "w-[10%]" },
      ]}
    >
      {items.map((item) => (
        <tr key={item.id}>
          <RowHead>
            <WithReview needed={item.review_reason !== null}>
              <Link href={`/admin/items/${item.id}`} className={rowActionClass}>
                {item.title}
              </Link>
            </WithReview>
          </RowHead>
          <Cell>{item.item_type_name}</Cell>
          <Cell>{item.category_name}</Cell>
          <Cell>{formatDate(item.recorded_at)}</Cell>
          <Cell>
            <span className="flex flex-wrap items-center gap-1">
              {item.video_source === "youtube" ? (
                <Badge size="sm" className="px-2" variant="youtube">
                  {strings.content.series.video.youtube}
                </Badge>
              ) : null}
              {item.video_duration_sec !== null ? <span>{videoLength(item.video_duration_sec)}</span> : null}
              {item.audio ? (
                <Badge size="sm" className="px-2" variant="quiet">
                  {itemCopy.audio}
                </Badge>
              ) : null}
              {item.video_source !== "youtube" && !item.audio ? itemCopy.noMedia : null}
            </span>
          </Cell>
          <Cell>
            <StateLabel state={item.state} />
          </Cell>
        </tr>
      ))}
    </AdminTable>
  );
}
