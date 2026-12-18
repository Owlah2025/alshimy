"use client";

import * as React from "react";

/**
 * One active lesson must not cost an upload in flight (D-119 item 13 with item 12).
 *
 * The curriculum shows one section and one lesson editor at a time. An upload control lives inside
 * that editor and aborts its transfer when it unmounts, so switching lessons would silently stop a
 * running upload. Instead, a control that is moving bytes holds its lesson: the editor stays
 * mounted, hidden, until the control lets go, and its section body with it.
 *
 * The builder shows one step at a time too, so the same control also holds its step: moving from
 * Curriculum to Pricing keeps the Curriculum step mounted, hidden, while an upload in it runs.
 */
type Hold = { set: (lessonID: string, key: string, holding: boolean) => void; held: ReadonlySet<string> };

const LessonUploadHoldContext = React.createContext<Hold | null>(null);

/** A registry of held keys; one per kind of thing an upload can keep mounted (lessons, steps). */
export function useLessonUploadHolds(): Hold {
  const holders = React.useRef(new Map<string, Set<string>>());
  const [held, setHeld] = React.useState<ReadonlySet<string>>(() => new Set());
  const set = React.useCallback((lessonID: string, key: string, holding: boolean) => {
    const keys = holders.current.get(lessonID) ?? new Set<string>();
    if (holding) keys.add(key);
    else keys.delete(key);
    if (keys.size > 0) holders.current.set(lessonID, keys);
    else holders.current.delete(lessonID);
    setHeld((current) => {
      const isHeld = holders.current.has(lessonID);
      if (isHeld === current.has(lessonID)) return current;
      const next = new Set(current);
      if (isHeld) next.add(lessonID);
      else next.delete(lessonID);
      return next;
    });
  }, []);
  return React.useMemo(() => ({ set, held }), [set, held]);
}

export function LessonUploadHoldProvider({ value, children }: { value: Hold; children: React.ReactNode }) {
  return <LessonUploadHoldContext.Provider value={value}>{children}</LessonUploadHoldContext.Provider>;
}

/** Keeps this lesson's editor, and its builder step, mounted while `holding` is true. */
export function useHoldLessonWhile(lessonID: string, holding: boolean): void {
  const hold = React.useContext(LessonUploadHoldContext);
  const key = React.useId();
  const set = hold?.set;
  React.useEffect(() => {
    if (!set) return;
    set(lessonID, key, holding);
    return () => set(lessonID, key, false);
  }, [set, lessonID, key, holding]);
  useHoldStepWhile(holding);
}

type StepHold = { step: string; set: Hold["set"] };
const StepHoldContext = React.createContext<StepHold | null>(null);

/** Lets the controls inside one builder step hold it. Rendered by the builder around each step. */
export function StepHoldProvider({ step, set, children }: { step: string; set: Hold["set"]; children: React.ReactNode }) {
  const value = React.useMemo(() => ({ step, set }), [step, set]);
  return <StepHoldContext.Provider value={value}>{children}</StepHoldContext.Provider>;
}

/** Keeps the builder step this control is in mounted while `holding` is true. A no-op elsewhere. */
export function useHoldStepWhile(holding: boolean): void {
  const hold = React.useContext(StepHoldContext);
  const key = React.useId();
  const step = hold?.step;
  const set = hold?.set;
  React.useEffect(() => {
    if (!set || !step) return;
    set(step, key, holding);
    return () => set(step, key, false);
  }, [set, step, key, holding]);
}
