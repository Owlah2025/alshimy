"use client";

import * as React from "react";
import { liveApi, type LiveStatus as Status } from "@/lib/api/admin-live";
import type { Promo } from "@/lib/api/promos";
import { pollWhileVisible } from "@/lib/live/poll";
import { LiveStatus } from "./live-status";
import { ManualLive } from "./manual-live";
import { PromoList } from "./promo-list";

/** How often the open screen asks again: another admin may start a stream, or YouTube may find one. */
const EVERY_MS = 15_000;

/** `/admin/live`: what YouTube is found to show, the stream an admin puts there, and the announcements (D5). */
export function LiveScreen({ initial, promos }: { initial: Status; promos: Promo[] }) {
  const [status, setStatus] = React.useState(initial);
  // Counted up when this admin changes something: an answer that was asked for before is then old.
  const [changes, setChanges] = React.useState(0);

  React.useEffect(
    () => pollWhileVisible(EVERY_MS, changes === 0 ? EVERY_MS : 0, () => liveApi.status().catch(() => undefined), setStatus),
    [changes],
  );
  const change = (next: React.SetStateAction<Status>) => {
    setStatus(next);
    setChanges((count) => count + 1);
  };

  return (
    <div className="mt-5 grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_420px]">
      <div className="flex min-w-0 flex-col gap-3">
        <LiveStatus status={status} />
        <ManualLive on={status.manual} onStarted={(manual) => change((current) => ({ ...current, manual }))} onStopped={change} />
      </div>
      <div className="min-w-0">
        <PromoList initial={promos} />
      </div>
    </div>
  );
}
