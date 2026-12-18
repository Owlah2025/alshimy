"use client";

import { useId, useState } from "react";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { copyLesson, getCopyTargets, type CopyTarget, type LessonCopyMode } from "@/lib/api/authoring";
import { currentCSRFToken } from "@/lib/identity/session";
import { describeApiError } from "@/lib/api/api-error";
import { Button } from "@/components/ui/button";
import { copyableTargets, lessonCopyResult } from "./lesson-copy-model";

/**
 * Copies a Lesson into a Section of another Course the Instructor owns (D-119 item 10). The copy
 * lands in that Course's draft; nothing here changes this Course.
 */
export function LessonCopyControl({
  courseID,
  lessonID,
  locale,
  labels,
}: {
  courseID: string;
  lessonID: string;
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
}) {
  const [open, setOpen] = useState(false);
  const [targets, setTargets] = useState<CopyTarget[] | null>(null);
  const [courseChoice, setCourseChoice] = useState("");
  const [sectionChoice, setSectionChoice] = useState("");
  const [mode, setMode] = useState<LessonCopyMode>("FULL_LESSON");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const baseID = useId();
  const title = (item: { title_ar: string; title_en: string }) => (locale === "ar" ? item.title_ar : item.title_en);

  async function start() {
    setOpen(true);
    setError(null);
    setDone(null);
    if (targets !== null) return;
    try {
      const loaded = copyableTargets(await getCopyTargets({ courseID, locale }));
      setTargets(loaded);
      if (loaded[0]) {
        setCourseChoice(loaded[0].course_id);
        setSectionChoice(loaded[0].sections[0]?.section_id ?? "");
      }
    } catch {
      setTargets([]);
      setError(labels.copyLoadFailed);
    }
  }

  function chooseCourse(id: string) {
    setCourseChoice(id);
    setSectionChoice(targets?.find((target) => target.course_id === id)?.sections[0]?.section_id ?? "");
  }

  async function submit() {
    if (saving || !courseChoice || !sectionChoice) return;
    setError(null);
    const csrf = currentCSRFToken();
    if (!csrf) {
      setError(labels.copyFailed);
      return;
    }
    setSaving(true);
    try {
      const copied = await copyLesson({
        courseID, lessonID, targetCourseID: courseChoice, targetSectionID: sectionChoice, mode, locale, csrf,
      });
      const result = lessonCopyResult(copied);
      setDone(labels[result.key].replace("{count}", String(result.count)));
      setOpen(false);
      // The destination may have gained a draft; list the targets afresh next time.
      setTargets(null);
    } catch (cause) {
      setError(describeApiError(cause, locale) || labels.copyFailed);
    } finally {
      setSaving(false);
    }
  }

  const sections = targets?.find((target) => target.course_id === courseChoice)?.sections ?? [];

  return (
    <div className="rounded-md border border-border bg-background px-3 py-2" data-testid="lesson-copy-control">
      <p className="font-display text-sm font-bold leading-snug text-foreground">{labels.copyLabel}</p>
      <p className="mt-1 text-xs leading-relaxed text-muted-foreground">{labels.copyHelp}</p>
      {!open ? (
        <Button type="button" size="sm" variant="outline" className="mt-2" onClick={() => void start()} data-testid="lesson-copy-action">
          {labels.copyAction}
        </Button>
      ) : targets === null ? null : targets.length === 0 ? (
        <p className="mt-2 text-xs text-muted-foreground">{error ? null : labels.copyNoTargets}</p>
      ) : (
        <div className="mt-2 grid gap-2">
          <label className="grid gap-1 text-xs text-foreground" htmlFor={`${baseID}-course`}>
            {labels.copyCourse}
            <select
              id={`${baseID}-course`}
              className="rounded-md border border-input bg-background px-2 py-1 text-sm"
              value={courseChoice}
              onChange={(event) => chooseCourse(event.target.value)}
              data-testid="lesson-copy-course"
            >
              {targets.map((target) => (
                <option key={target.course_id} value={target.course_id}>
                  {title(target)}
                </option>
              ))}
            </select>
          </label>
          <label className="grid gap-1 text-xs text-foreground" htmlFor={`${baseID}-section`}>
            {labels.copySection}
            <select
              id={`${baseID}-section`}
              className="rounded-md border border-input bg-background px-2 py-1 text-sm"
              value={sectionChoice}
              onChange={(event) => setSectionChoice(event.target.value)}
              data-testid="lesson-copy-section"
            >
              {sections.map((section) => (
                <option key={section.section_id} value={section.section_id}>
                  {title(section)}
                </option>
              ))}
            </select>
          </label>
          <fieldset className="grid gap-1">
            <legend className="text-xs text-foreground">{labels.copyModeLabel}</legend>
            {(
              [
                ["FULL_LESSON", labels.copyModeFull, labels.copyModeFullHelp],
                ["STRUCTURE_ONLY", labels.copyModeStructure, labels.copyModeStructureHelp],
              ] as const
            ).map(([value, label, help]) => (
              <label key={value} className="flex items-start gap-2 text-xs text-foreground">
                <input
                  type="radio"
                  name={`${baseID}-mode`}
                  value={value}
                  checked={mode === value}
                  onChange={() => setMode(value)}
                  data-testid={`lesson-copy-mode-${value}`}
                />
                <span>
                  <span className="font-semibold">{label}</span>
                  <span className="block text-muted-foreground">{help}</span>
                </span>
              </label>
            ))}
          </fieldset>
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              disabled={saving || !sectionChoice}
              onClick={() => void submit()}
              data-testid="lesson-copy-submit"
            >
              {labels.copySubmit}
            </Button>
            <Button type="button" size="sm" variant="ghost" disabled={saving} onClick={() => setOpen(false)}>
              {labels.copyCancel}
            </Button>
          </div>
        </div>
      )}
      {done ? (
        <p role="status" className="mt-2 text-xs text-foreground" data-testid="lesson-copy-done">
          {done}
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="mt-2 text-xs text-destructive">
          {error}
        </p>
      ) : null}
    </div>
  );
}
