"use client";

import * as React from "react";
import { Pencil, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { promosApi, type Promo } from "@/lib/api/promos";
import { formatFullDate } from "@/lib/formatters/lesson-date";
import { strings } from "@/lib/strings";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { Notice, type NoticeValue } from "./notice";
import { iconButtonClass, Panel } from "./panel";
import { PromoForm } from "./promo-form";
import { useAction } from "./use-action";

const copy = strings.promos;

/** «الإعلانات» on the live screen (spec 004, D7): every announcement with its days, and the form of one of them. */
export function PromoList({ initial }: { initial: Promo[] }) {
  const [promos, setPromos] = React.useState(initial);
  const [editing, setEditing] = React.useState<Promo | "new" | null>(null);
  const [deleting, setDeleting] = React.useState<Promo | null>(null);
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
  const open = (promo: Promo | "new") => {
    setNotice(null);
    setEditing(promo);
  };
  /** Which one shows, and in what order they stand, is the server's to say. */
  const refresh = () => promosApi.list().then(setPromos, () => undefined);
  const saved = (promo: Promo) => {
    const known = promos.some(({ id }) => id === promo.id);
    setPromos(known ? promos.map((old) => (old.id === promo.id ? promo : old)) : [promo, ...promos]);
    close();
    setNotice({ ok: known ? copy.saved : copy.added });
    void refresh();
  };

  return (
    <>
      {editing ? (
        <PromoForm promo={editing === "new" ? null : editing} onSaved={saved} onCancel={() => leave(close)} onDirty={setDirty} />
      ) : (
        <Panel title={copy.title} testID="promos">
          <div className="-mt-2.5">
            <p className="text-[13px] leading-[1.7] text-muted-foreground">{copy.intro}</p>
            <Notice value={notice} className="mt-3.5" />
          </div>
          {promos.length === 0 ? (
            <p className="rounded-[10px] bg-background p-3 text-[13px] text-nav-muted">{copy.empty}</p>
          ) : (
            <ul className="overflow-hidden rounded-[10px] border border-border">
              {promos.map((promo) => (
                <li key={promo.id} className="flex items-center gap-2 border-b border-table-line py-2 pe-1 ps-3.5 last:border-b-0">
                  <span className="flex min-w-0 flex-1 flex-col items-start gap-1">
                    <span className="max-w-full break-words text-small font-semibold leading-snug">{promo.title}</span>
                    <span className="text-xs text-muted-foreground">{copy.days(formatFullDate(promo.starts_on), formatFullDate(promo.ends_on))}</span>
                    <PromoState promo={promo} />
                  </span>
                  <span className="flex shrink-0">
                    <button type="button" className={iconButtonClass} aria-label={copy.editAria(promo.title)} onClick={() => open(promo)}>
                      <Pencil aria-hidden />
                    </button>
                    <button
                      type="button"
                      className={`${iconButtonClass} text-destructive`}
                      aria-label={strings.content.taxonomy.delete(promo.title)}
                      onClick={() => {
                        action.setError(null);
                        setNotice(null);
                        setDeleting(promo);
                      }}
                    >
                      <Trash2 aria-hidden />
                    </button>
                  </span>
                </li>
              ))}
            </ul>
          )}
          <Button ref={addButton} type="button" variant="secondary" size="sm" className="self-start text-small" onClick={() => open("new")}>
            {copy.add}
          </Button>
        </Panel>
      )}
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
            await promosApi.delete(deleting);
            setPromos((list) => list.filter((promo) => promo.id !== deleting.id));
            setDeleting(null);
            setNotice({ ok: copy.deleted });
            void refresh();
          })
        }
      />
      {dialog}
    </>
  );
}

/** ظاهر دلوقتي, جاي or خلص. Of two at the same time only the newer one shows, and the other says why it does not. */
function PromoState({ promo }: { promo: Promo }) {
  if (promo.when === "now" && !promo.shown) return <span className="text-xs text-muted-foreground">{copy.behind}</span>;
  return (
    <Badge size="sm" variant={promo.when === "now" ? "completed" : promo.when === "later" ? "pending" : "quiet"}>
      {copy.when[promo.when]}
    </Badge>
  );
}
