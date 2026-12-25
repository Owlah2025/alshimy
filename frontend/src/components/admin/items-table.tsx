"use client";

import * as React from "react";
import Link from "next/link";
import { EmptyState } from "@/components/common/empty-state";
import { Badge } from "@/components/ui/badge";
import type { Item } from "@/lib/api/content";
import { formatDate } from "@/lib/formatters/date";
import { strings } from "@/lib/strings";
import { useFilms } from "@/lib/upload/upload-provider";
import { StateLabel, WithReview } from "./state-label";
import { AdminTable, Cell, RowHead, rowActionClass } from "./table";
import { useHasVideoBadge, VideoBadges } from "./video-badges";

const copy = strings.content.item;

/** The standalone items, newest first (AdminImport table pattern; not drawn in the prototype). */
export function ItemsTable({ items: initial, filtered }: { items: Item[]; filtered: boolean }) {
  const [items, setItems] = React.useState(initial);
  // Another page or filter brings other rows from the server.
  const [given, setGiven] = React.useState(initial);
  if (given !== initial) {
    setGiven(initial);
    setItems(initial);
  }
  useFilms(items, (itemID, change) => setItems((current) => current.map((item) => (item.id === itemID ? change(item) : item))));

  if (items.length === 0) {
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
      testID="items-table"
      minWidth="min-w-[760px]"
      columns={[
        { label: copy.columns.title, className: "w-[34%]" },
        { label: copy.columns.type, className: "w-[12%]" },
        { label: copy.columns.category, className: "w-[12%]" },
        { label: copy.columns.date, className: "w-[15%]" },
        { label: copy.columns.media, className: "w-[17%]" },
        { label: copy.columns.state, className: "w-[10%]" },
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
            <Media item={item} />
          </Cell>
          <Cell>
            <StateLabel state={item.state} />
          </Cell>
        </tr>
      ))}
    </AdminTable>
  );
}

/** «الفيديو والصوت» of one item. */
function Media({ item }: { item: Item }) {
  const hasVideo = useHasVideoBadge(item);
  return (
    <span className="flex flex-wrap items-center gap-1">
      <VideoBadges item={item} />
      {item.sound ? (
        <Badge size="sm" className="px-2" variant="quiet">
          {copy.audio}
        </Badge>
      ) : null}
      {!hasVideo && !item.sound ? copy.noMedia : null}
    </span>
  );
}
