import Link from "next/link";
import type { TodoCard } from "@/lib/admin/board";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { headingClass } from "./heading";

const words = strings.board;

const colours: Record<TodoCard["id"], string> = {
  questions: "text-heading",
  publish: "text-badge-ongoing-foreground",
  failed: "text-destructive",
  grading: "text-heading",
  lessons: "text-destructive",
};

/** «محتاج منك»: what waits for an admin, each with the way to it. A card with a zero is quiet. */
export function TodoCards({ cards }: { cards: TodoCard[] }) {
  return (
    <section aria-labelledby="board-waiting" data-testid="board-waiting">
      <h2 id="board-waiting" className={cn(headingClass, "mb-2.5")}>
        {words.waiting}
      </h2>
      {cards.length === 0 ? (
        <p className="rounded-lg border border-border bg-card p-4 text-[15px] text-muted-foreground">{words.nothing}</p>
      ) : (
        <ul className="grid grid-cols-2 gap-3 lg:grid-cols-5">
          {cards.map(({ id, count, hint, href }) => (
            <li key={id} className="flex">
              <Link
                href={href}
                data-testid={`board-${id}`}
                className="flex min-w-0 flex-1 flex-col gap-1 rounded-lg border border-border bg-card p-4 hover:border-sh-gold-500 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span className={cn("text-[32px] font-semibold leading-[1.1]", count > 0 ? colours[id] : "text-muted-foreground")}>
                  {count.toLocaleString("en")}
                </span>
                <span className="text-[15px] font-semibold leading-[1.6] text-foreground">{words.cards[id]}</span>
                {hint === null ? null : <span className="text-[13px] leading-[1.6] text-muted-foreground">{hint}</span>}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
