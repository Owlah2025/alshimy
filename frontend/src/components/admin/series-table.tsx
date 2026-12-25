import Link from "next/link";
import { EmptyState } from "@/components/common/empty-state";
import { Badge } from "@/components/ui/badge";
import type { Series } from "@/lib/api/content";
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
