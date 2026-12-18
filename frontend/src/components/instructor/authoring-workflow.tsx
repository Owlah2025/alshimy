"use client";

import * as React from "react";
import { Check, ChevronLeft, ChevronRight, Loader2 } from "lucide-react";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { cn } from "@/lib/utils";
import {
  sectionAfter,
  type AuthoringPlan,
  type AuthoringSectionKey,
  type AuthoringSectionPlan,
  type AuthoringSectionState,
} from "./authoring-plan";
import { searchForStep, stepFromSearch, stepNeighbours } from "./builder-steps";
import { StepHoldProvider, useLessonUploadHolds } from "./lesson-upload-hold";

type AuthoringLabels = Dictionary["instructor"]["authoring"];

/**
 * A request to move on, raised by a section that has just completed a real action.
 *
 * It carries a token rather than being a bare key because the same section may progress twice in a
 * row — save, edit, save again — and the shell has to treat the second one as a new event. The
 * token is the only thing that changes then.
 */
export type AuthoringAdvance = { token: number; from: AuthoringSectionKey };

/**
 * Replaces the builder's query string without a navigation, so a reload or a shared link opens the
 * same step and Lesson. Next.js keeps its own router in step with `history.replaceState`.
 */
export function writeBuilderAddress(step: AuthoringSectionKey, lesson?: string | null) {
  if (typeof window === "undefined") return;
  const search = searchForStep(window.location.search, step, lesson);
  const next = `${window.location.pathname}${search}${window.location.hash}`;
  if (next !== `${window.location.pathname}${window.location.search}${window.location.hash}`) {
    window.history.replaceState(null, "", next);
  }
}

/**
 * The course-specific builder (D-119 item 13): one active step at a time.
 *
 * The rules it enforces:
 *
 *  - Exactly one step is shown. Every step stays directly reachable from the step list — nothing is
 *    locked or ordered by force — so an instructor correcting a title on a course whose curriculum
 *    is already built goes straight there. Previous and Next walk the same list.
 *
 *  - The address names the step (`?step=`), so a reload, a bookmark or a link from elsewhere opens
 *    it. Without one, the builder opens where the work continues: the first step the instructor
 *    still has to act on, derived from server state.
 *
 *  - The active step changes only on an explicit act: choosing a step, Previous/Next, or a
 *    progression a step raises after the server accepted its save (`advance`). Never on blur, a
 *    field change, or a background refresh that recomputed the plan — a step that moves while
 *    someone is typing is the failure this spells out.
 *
 *  - Every step in the list says whether anything is outstanding in it, so a step that is not
 *    shown never hides a validation problem.
 */
export function AuthoringWorkflow({
  plan,
  labels,
  curriculumLabels,
  children,
  courseID,
  jump,
  footNote,
  stepLabels,
}: {
  plan: AuthoringPlan;
  labels: AuthoringLabels;
  curriculumLabels: Dictionary["instructor"]["curriculum"];
  /** A request from the builder's header ("Publish now") to open a step; a new token re-opens it. */
  jump?: { step: AuthoringSectionKey; token: number };
  /** The sticky bar's status line: what the Course's standing means for Students right now. */
  footNote?: React.ReactNode;
  stepLabels: Dictionary["instructor"]["v3"];
  /** One node per step key. A key with no node is not shown. */
  children: Partial<Record<AuthoringSectionKey, React.ReactNode>>;
  /** Selecting a different course starts the builder again from that course's own state. */
  courseID: string;
}) {
  const visible = plan.sections.filter((section) => Boolean(children[section.key]));
  const available = visible.map((section) => section.key);
  const [active, setActive] = React.useState<AuthoringSectionKey>(plan.nextSection);
  const headingRef = React.useRef<HTMLHeadingElement>(null);
  const moved = React.useRef(false);

  // The arrival step, recomputed only when the course changes. Deliberately not keyed on the plan:
  // the plan changes on every save, and re-deriving the step from it would move the builder under
  // the instructor's hands every time the studio re-read the course. The first arrival honours the
  // address; switching course starts from that course's own state.
  const arrival = React.useRef<string | null>(null);
  React.useEffect(() => {
    if (arrival.current === courseID) return;
    const first = arrival.current === null;
    arrival.current = courseID;
    const step = first
      ? stepFromSearch(window.location.search, available, plan.nextSection)
      : stepFromSearch("", available, plan.nextSection);
    setActive(step);
    if (!first) writeBuilderAddress(step, null);
  }, [available, courseID, plan.nextSection]);

  const go = React.useCallback((step: AuthoringSectionKey) => {
    moved.current = true;
    setActive(step);
    writeBuilderAddress(step, null);
  }, []);

  // A step chosen on purpose takes the focus with it, so keyboard and screen-reader users land on
  // what they asked for instead of staying on a button whose content just changed.
  React.useEffect(() => {
    if (!moved.current) return;
    moved.current = false;
    headingRef.current?.focus();
  }, [active]);

  const advance = React.useCallback(
    (from: AuthoringSectionKey) => go(sectionAfter(plan, from)),
    [go, plan],
  );

  const jumped = React.useRef(jump?.token ?? 0);
  React.useEffect(() => {
    if (!jump || jump.token === jumped.current) return;
    jumped.current = jump.token;
    go(jump.step);
  }, [go, jump]);

  // A step with an upload running in it stays mounted, hidden, when another step is shown: its
  // controls abort their transfers when they unmount.
  const stepHolds = useLessonUploadHolds();

  const shown = available.includes(active) ? active : (available[0] ?? active);
  const section = visible.find((candidate) => candidate.key === shown);
  const { previous, next } = stepNeighbours(available, shown);

  // On a phone the strip scrolls sideways; keep the current step wholly on screen. The strip is
  // scrolled by a delta (works the same in RTL and LTR), never with scrollIntoView, which would
  // also scroll the page and move the focus origin.
  const stepsNav = React.useRef<HTMLElement>(null);
  React.useEffect(() => {
    const nav = stepsNav.current;
    const current = nav?.querySelector<HTMLElement>('[aria-current="step"]');
    if (!nav || !current || nav.scrollWidth <= nav.clientWidth) return;
    const strip = nav.getBoundingClientRect();
    const step = current.getBoundingClientRect();
    if (step.left < strip.left) nav.scrollBy({ left: step.left - strip.left - 8 });
    else if (step.right > strip.right) nav.scrollBy({ left: step.right - strip.right + 8 });
  }, [shown]);

  return (
    <AuthoringAdvanceContext.Provider value={advance}>
      <div data-testid="authoring-workflow" data-active-step={shown}>
        {/* The V3 prototype's stepper (D-119 item 13): one strip, one active step, each step's state
            in its numbered circle and in its accessible name, never by colour alone. */}
        <nav ref={stepsNav} aria-label={labels.stepsNav} className="overflow-x-auto pb-0.5 [scrollbar-width:thin]">
          <ol className="flex gap-1.5" data-testid="authoring-steps">
            {visible.map((step, index) => {
              const current = step.key === shown;
              const done = step.state === "COMPLETE";
              const warn = step.state === "ATTENTION" || (step.state === "INCOMPLETE" && step.outstanding.length > 0);
              // Every state is spoken: the subline that also says it is hidden on narrow screens.
              const stateWord = done
                ? stepLabels.stepComplete
                : warn
                  ? stepLabels.stepAttention
                  : step.state === "PROCESSING"
                    ? labels.stateProcessing
                    : step.state === "OPTIONAL"
                      ? labels.stateOptional
                      : "";
              return (
                <li key={step.key} className="flex shrink-0 grow basis-auto max-md:grow-0">
                  <button
                    type="button"
                    onClick={() => go(step.key)}
                    aria-current={current ? "step" : undefined}
                    aria-controls="authoring-step-panel"
                    aria-label={`${index + 1}. ${labels.section[step.key].title}${stateWord ? ` — ${stateWord}` : ""}`}
                    data-testid={`authoring-toggle-${step.key}`}
                    data-state-name={step.state}
                    className={cn(
                      "flex min-h-[52px] w-full items-center gap-2.5 rounded-md border px-3.5 py-2 text-start transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                      current
                        ? "border-primary bg-gx-blue-50 text-primary shadow-[inset_0_0_0_1px_hsl(var(--primary))] dark:bg-primary/15"
                        : "border-border bg-card text-gx-ink-700 hover:bg-muted dark:text-muted-foreground",
                    )}
                  >
                    <StepNumber index={index + 1} current={current} done={done} warn={warn} processing={step.state === "PROCESSING"} />
                    <span className="flex min-w-0 flex-col">
                      <span className={cn("text-[0.85rem] font-semibold leading-tight", !current && "max-md:hidden")}>
                        {labels.section[step.key].title}
                      </span>
                      <SectionSubline
                        section={step}
                        plan={plan}
                        labels={labels}
                        curriculumLabels={curriculumLabels}
                      />
                    </span>
                  </button>
                </li>
              );
            })}
          </ol>
        </nav>
        {section ? (
          <section
            id="authoring-step-panel"
            aria-labelledby="authoring-step-title"
            data-testid={`authoring-section-${section.key}`}
            data-state-name={section.state}
            className="mt-[18px] text-foreground"
          >
            <div className="mb-3.5">
              <h2
                id="authoring-step-title"
                ref={headingRef}
                tabIndex={-1}
                className="font-display text-[1.2rem] font-bold leading-tight text-foreground focus-visible:outline-none"
              >
                {labels.section[section.key].title}
              </h2>
              <p className="mt-1 max-w-[75ch] text-[0.85rem] leading-relaxed text-muted-foreground">
                {labels.section[section.key].lead}
              </p>
            </div>
            {/* One keyed slot per step, so a step keeps its place in the tree whether it is shown or
                held hidden, and React never remounts it on the switch. */}
            {visible.map((step) =>
              step.key === shown || stepHolds.held.has(step.key) ? (
                <div
                  key={step.key}
                  hidden={step.key !== shown}
                  data-testid={step.key === shown ? undefined : `authoring-held-step-${step.key}`}
                >
                  <StepHoldProvider step={step.key} set={stepHolds.set}>
                    {children[step.key]}
                  </StepHoldProvider>
                </div>
              ) : null,
            )}
          </section>
        ) : null}
        {/* The prototype's builder foot: sticky at the bottom of the viewport, the draft's status on
            one side and Previous / Next on the other. */}
        <div
          data-testid="builder-foot"
          data-sticky-foot=""
          className="sticky bottom-0 z-20 mt-5 flex flex-wrap items-center justify-between gap-2.5 rounded-lg border border-border bg-card/90 px-4 py-3 shadow-md backdrop-blur-md"
        >
          <span className="flex items-center gap-2 text-[0.85rem] text-muted-foreground">
            <Check className="size-[18px] shrink-0" aria-hidden />
            {footNote}
          </span>
          <div className="flex flex-wrap items-center gap-2">
            {previous ? (
              <button
                type="button"
                onClick={() => go(previous)}
                data-testid="authoring-previous"
                className="inline-flex min-h-10 items-center gap-2 rounded-md border border-border bg-card px-4 font-display text-[0.88rem] font-semibold text-foreground transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
              >
                {/* Logical direction: the chevrons mirror under RTL. */}
                <ChevronLeft className="size-[18px] rtl:rotate-180" aria-hidden />
                {stepLabels.previous}
              </button>
            ) : null}
            {next ? (
              <button
                type="button"
                onClick={() => go(next)}
                data-testid="authoring-next"
                className="inline-flex min-h-10 items-center gap-2 rounded-md border border-primary bg-primary px-4 font-display text-[0.88rem] font-semibold text-primary-foreground transition-colors hover:bg-[#1a44c0] hover:shadow-[0_8px_24px_rgba(79,124,255,0.28)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
              >
                {stepLabels.nextStep.replace("{step}", labels.section[next].title)}
                <ChevronRight className="size-[18px] rtl:rotate-180" aria-hidden />
              </button>
            ) : null}
          </div>
        </div>
      </div>
    </AuthoringAdvanceContext.Provider>
  );
}

const AuthoringAdvanceContext = React.createContext<
  ((from: AuthoringSectionKey) => void) | null
>(null);

/**
 * The progression hook a section calls once its own action has actually succeeded.
 *
 * It is a hook rather than a prop threaded through five components because the call site is always
 * the innermost one — the handler that just heard the server say yes — and passing a callback down
 * to each of them would make it easy to fire from somewhere that had not.
 */
export function useAuthoringAdvance(): (from: AuthoringSectionKey) => void {
  const advance = React.useContext(AuthoringAdvanceContext);
  return React.useCallback(
    (from: AuthoringSectionKey) => advance?.(from),
    [advance],
  );
}

/**
 * The explicit "I am done with this part" control.
 *
 * It saves nothing and validates nothing — the panel above it already owns whatever writing there
 * was to do — so it is deliberately a secondary control. Its only job is to be the intentional act
 * that a collapse is allowed to follow.
 */
export function AuthoringContinue({
  section,
  label,
}: {
  section: AuthoringSectionKey;
  label: string;
}) {
  const advance = useAuthoringAdvance();
  return (
    <button
      type="button"
      onClick={() => advance(section)}
      data-testid={`authoring-continue-${section}`}
      className="inline-flex h-9 items-center rounded-md border border-border px-4 text-sm font-semibold text-foreground transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
    >
      {label}
    </button>
  );
}

/**
 * Bridges a progression that completes outside this subtree.
 *
 * The basics form's save is issued by the studio, not by the disclosure, so the disclosure cannot
 * watch the promise. The studio increments a token when the server accepts, and this advances once
 * per increment. The initial render is deliberately not an advance: mounting is not progress.
 */
export function AuthoringAdvanceOn({
  section,
  token,
}: {
  section: AuthoringSectionKey;
  token: number;
}) {
  const advance = useAuthoringAdvance();
  const seen = React.useRef(token);
  React.useEffect(() => {
    if (seen.current === token) return;
    seen.current = token;
    advance(section);
  }, [advance, section, token]);
  return null;
}

function StepNumber({
  index,
  current,
  done,
  warn,
  processing,
}: {
  index: number;
  current: boolean;
  done: boolean;
  warn: boolean;
  processing: boolean;
}) {
  const base = "grid size-[26px] shrink-0 place-items-center rounded-full text-[0.8rem] font-bold";
  if (current) return <span className={cn(base, "bg-primary text-white")}>{index}</span>;
  if (processing) {
    return (
      <span className={cn(base, "bg-gx-blue-50 text-primary dark:bg-primary/15")}>
        <Loader2 className="size-3.5 animate-spin" aria-hidden />
      </span>
    );
  }
  if (done) {
    return (
      <span className={cn(base, "bg-gx-success-soft text-gx-success-strong")}>
        <Check className="size-3.5" aria-hidden />
      </span>
    );
  }
  if (warn) return <span className={cn(base, "bg-[#fff4e0] text-[#8a4b00]")}>!</span>;
  return <span className={cn(base, "bg-muted text-foreground")}>{index}</span>;
}

function SectionSubline({
  section,
  plan,
  labels,
  curriculumLabels,
}: {
  section: AuthoringSectionPlan;
  plan: AuthoringPlan;
  labels: AuthoringLabels;
  curriculumLabels: Dictionary["instructor"]["curriculum"];
}) {
  const parts: string[] = [];

  if (section.key === "CURRICULUM") {
    parts.push(`${curriculumLabels.sectionCount}: ${plan.sectionCount}`);
    parts.push(`${curriculumLabels.lessonCount}: ${plan.lessonCount}`);
  }

  if (section.state === "ATTENTION") {
    parts.push(labels.stateAttention);
  } else if (section.outstanding.length > 0) {
    // The count travels with the closed header on purpose: a collapsed section that is quietly
    // holding two unmet requirements is the one thing this pattern must never do.
    parts.push(`${labels.outstanding}: ${section.outstanding.length}`);
  } else if (section.state === "PROCESSING") {
    // Attached and still being worked on by the server. Said plainly, because it is real, and not
    // counted as something the instructor has to do, because it is not.
    parts.push(labels.stateProcessing);
  } else if (section.state === "OPTIONAL") {
    // Nothing attached and the server asks for nothing. Naming it "not finished" would invent a
    // requirement the product does not have.
    parts.push(labels.stateOptional);
  } else if (section.state === "COMPLETE") {
    parts.push(labels.stateComplete);
  } else {
    parts.push(labels.stateIncomplete);
  }

  return (
    <span
      className={cn(
        "text-[0.72rem] leading-snug max-[1100px]:hidden",
        section.state === "ATTENTION" ? "font-semibold text-destructive" : "text-muted-foreground",
      )}
      data-testid={`authoring-subline-${section.key}`}
    >
      {parts.join(" · ")}
    </span>
  );
}

