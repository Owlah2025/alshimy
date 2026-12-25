import { strings } from "@/lib/strings";

const copy = strings.settings.sessions;

/** The times come written, so the server and the browser print the same text. */
export type OwnSessionRow = { id: string; current: boolean; signedIn: string; lastUsed: string };

/** Where an account is open (spec 009, D9; spec 007, D10): in the panel for an admin, in «حسابي» for a student. */
export function SessionList({ sessions }: { sessions: OwnSessionRow[] }) {
  return (
    <ul className="overflow-hidden rounded-[10px] border border-border" data-testid="own-sessions">
      {sessions.map((session) => (
        <li key={session.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-table-line px-3.5 py-2.5 last:border-b-0">
          <span className="min-w-[140px] flex-1">
            <span className="block text-small font-semibold">{copy.signedIn(session.signedIn)}</span>
            <span className="block text-[13px] text-muted-foreground">{copy.lastUsed(session.lastUsed)}</span>
          </span>
          {session.current ? (
            <span className="shrink-0 rounded-[6px] bg-badge-completed px-2 py-0.5 text-xs font-semibold text-badge-completed-foreground">
              {copy.current}
            </span>
          ) : null}
        </li>
      ))}
    </ul>
  );
}
