"use client";

import * as React from "react";
import { takeDeletedNote } from "@/lib/identity/deleted-note";
import { strings } from "@/lib/strings";

/** Said once at the top of the home page to whoever has just deleted the account (US11 of spec 007). */
export function DeletedNote() {
  const [shown, setShown] = React.useState(false);
  React.useEffect(() => {
    if (takeDeletedNote()) setShown(true);
  }, []);
  return (
    <div role="status" className="empty:hidden">
      {shown ? (
        <p className="rounded-lg bg-badge-completed px-4 py-3 text-[15px] font-medium text-badge-completed-foreground">{strings.account.remove.done}</p>
      ) : null}
    </div>
  );
}
