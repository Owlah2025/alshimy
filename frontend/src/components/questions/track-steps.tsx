import { Check, X } from "lucide-react";
import type { Tracked } from "@/lib/api/questions";
import { reachedSteps } from "@/lib/questions/track";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.track;

/** How far the question is (Track artboard). A closed one ends with «اتقفل». */
export function TrackSteps({ status }: { status: Tracked["status"] }) {
  const closed = status === "closed";
  const names = [words.received, words.inProgress, closed ? words.ended : words.answered];
  const reached = reachedSteps(status);
  return (
    <ol aria-label={words.steps} className="flex pt-1" data-testid="track-steps">
      {names.map((name, index) => {
        const done = index < reached;
        const Icon = closed && index === names.length - 1 ? X : Check;
        return (
          <li
            key={name}
            aria-current={index === reached - 1 ? "step" : undefined}
            className={cn(
              "relative flex flex-1 flex-col items-center gap-1.5 text-xs",
              done ? "font-medium text-foreground" : "text-muted-foreground",
              // The line from the step before, which is on the right.
              index > 0 && "before:absolute before:end-1/2 before:start-[-50%] before:top-[15px] before:h-0.5 before:-z-0",
              index > 0 && (done ? "before:bg-primary" : "before:bg-input"),
            )}
          >
            <span
              className={cn(
                "relative z-10 flex size-8 items-center justify-center rounded-full border-2",
                done ? "border-primary bg-primary text-primary-foreground" : "border-input bg-background",
              )}
            >
              {done ? <Icon className="size-4" strokeWidth={2.5} aria-hidden /> : null}
            </span>
            {name}
          </li>
        );
      })}
    </ol>
  );
}
