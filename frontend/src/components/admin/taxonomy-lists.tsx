"use client";

import * as React from "react";
import { ArrowDown, ArrowUp, Check, Pencil, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Input } from "@/components/ui/input";
import { adminMessage, fieldMessages } from "@/lib/admin/messages";
import { contentApi, type Term, type Vocabulary } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { Notice } from "./notice";
import { Panel } from "./panel";
import { useAction } from "./use-action";

const copy = strings.content.taxonomy;
const iconButton =
  "inline-flex size-11 shrink-0 items-center justify-center rounded-md text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 [&_svg]:size-[18px]";

/** علوم beside the types of standalone items (BR-C1, BR-C2): two lists that work the same way. */
export function TaxonomyLists({ categories, itemTypes }: { categories: Term[]; itemTypes: Term[] }) {
  return (
    <div className="mt-5 flex flex-wrap items-start gap-5">
      <TermList kind="categories" initial={categories} />
      <TermList kind="item-types" initial={itemTypes} />
    </div>
  );
}

function TermList({ kind, initial }: { kind: Vocabulary; initial: Term[] }) {
  const own = copy[kind];
  const [terms, setTerms] = React.useState(initial);
  const [name, setName] = React.useState("");
  const [editing, setEditing] = React.useState<{ id: string; name: string } | null>(null);
  const [deleting, setDeleting] = React.useState<Term | null>(null);
  const action = useAction();
  const replace = (term: Term) => setTerms((list) => list.map((row) => (row.id === term.id ? term : row)));

  const move = (index: number, by: number) => {
    const ids = terms.map((term) => term.id);
    [ids[index], ids[index + by]] = [ids[index + by], ids[index]];
    void action.run(async () => setTerms(await contentApi.orderTerms(kind, ids)));
  };
  const rename = (term: Term) =>
    void action.run(async () => {
      const next = editing?.name.trim() ?? "";
      if (next !== term.name) replace(await contentApi.renameTerm(kind, term, next));
      setEditing(null);
    });
  // A refused name is said by name; anything else by its own sentence.
  const refusedName = fieldMessages(action.error).name;

  return (
    <Panel title={own.title} className="flex-[1_1_340px]" testID={`terms-${kind}`}>
      <p className="-mt-2 text-[13px] text-muted-foreground">{copy.note}</p>
      {terms.length === 0 ? (
        <p className="rounded-[10px] bg-background p-3 text-[13px] text-nav-muted">{own.empty}</p>
      ) : (
        <ol className="overflow-hidden rounded-[10px] border border-border">
          {terms.map((term, index) => {
            const used = term.usage_count + term.deleted_usage_count;
            const usage =
              used === 0
                ? copy.usage(0)
                : [
                    copy.usage(term.usage_count > 0 ? term.usage_count : 0),
                    term.deleted_usage_count > 0 ? copy.deletedUsage(term.deleted_usage_count) : null,
                  ]
                    .filter(Boolean)
                    .join(" ");
            return (
              <li key={term.id} className="flex flex-wrap items-center gap-x-1 border-b border-table-line py-1 pe-1 ps-3.5 last:border-b-0">
                {editing?.id === term.id ? (
                  <form
                    className="flex min-w-0 flex-1 items-center gap-1"
                    onSubmit={(event) => {
                      event.preventDefault();
                      rename(term);
                    }}
                  >
                    <Input
                      autoFocus
                      controlSize="sm"
                      aria-label={copy.rename(term.name)}
                      value={editing.name}
                      onChange={(event) => setEditing({ id: term.id, name: event.target.value })}
                      onKeyDown={(event) => {
                        if (event.key === "Escape") setEditing(null);
                      }}
                    />
                    <button type="submit" className={iconButton} disabled={action.busy} aria-label={strings.content.save}>
                      <Check aria-hidden />
                    </button>
                    <button type="button" className={iconButton} aria-label={strings.content.cancel} onClick={() => setEditing(null)}>
                      <X aria-hidden />
                    </button>
                  </form>
                ) : (
                  <>
                    <span className="min-w-[96px] flex-1 py-1">
                      <span className="block break-words text-small font-semibold leading-snug">{term.name}</span>
                      <span className="block text-xs text-muted-foreground">{usage}</span>
                    </span>
                    <span className="flex">
                      <button type="button" className={iconButton} disabled={index === 0 || action.busy} aria-label={copy.moveUp(term.name)} onClick={() => move(index, -1)}>
                        <ArrowUp aria-hidden />
                      </button>
                      <button type="button" className={iconButton} disabled={index === terms.length - 1 || action.busy} aria-label={copy.moveDown(term.name)} onClick={() => move(index, 1)}>
                        <ArrowDown aria-hidden />
                      </button>
                      <button type="button" className={iconButton} aria-label={copy.rename(term.name)} onClick={() => setEditing({ id: term.id, name: term.name })}>
                        <Pencil aria-hidden />
                      </button>
                      <button
                        type="button"
                        className={`${iconButton} text-destructive`}
                        disabled={action.busy}
                        aria-label={copy.delete(term.name)}
                        onClick={() => {
                          action.setError(null);
                          setDeleting(term);
                        }}
                      >
                        <Trash2 aria-hidden />
                      </button>
                    </span>
                  </>
                )}
              </li>
            );
          })}
        </ol>
      )}
      <form
        className="flex gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          void action.run(async () => {
            const created = await contentApi.createTerm(kind, name.trim());
            setTerms((list) => [...list, created]);
            setName("");
          });
        }}
      >
        <Input controlSize="sm" aria-label={own.name} placeholder={own.name} value={name} onChange={(event) => setName(event.target.value)} />
        <Button type="submit" variant="secondary" size="sm" disabled={action.busy || name.trim() === ""} className="shrink-0">
          {own.add}
        </Button>
      </form>
      {action.error && !deleting ? (
        refusedName ? (
          <p role="alert" className="text-[13px] font-medium text-destructive">
            {own.name}: {refusedName}
          </p>
        ) : (
          <Notice value={{ error: action.error }} />
        )
      ) : null}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null);
        }}
        title={copy.deleteTitle(deleting?.name ?? "")}
        body={copy.deleteBody}
        confirmLabel={strings.content.delete}
        cancelLabel={strings.content.cancel}
        busy={action.busy}
        error={deleting && action.error ? adminMessage(action.error) : null}
        onConfirm={() =>
          void action.run(async () => {
            if (!deleting) return;
            await contentApi.deleteTerm(kind, deleting);
            setTerms((list) => list.filter((term) => term.id !== deleting.id));
            setDeleting(null);
          })
        }
      />
    </Panel>
  );
}
