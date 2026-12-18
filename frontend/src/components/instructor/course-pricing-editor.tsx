"use client";

import { useEffect, useId, useState } from "react";
import { useLocale } from "@/lib/i18n/locale-provider";
import { filsToKwdInput, formatFils, parseKwdToFils } from "@/lib/formatters/currency";
import type { CourseWire } from "@/lib/api/authoring";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Info } from "lucide-react";

type PriceLabels = Dictionary["instructor"]["price"];

type PendingChange = { sectionID: string | null; title: string; fils: number; previous: number | null };

/**
 * The owner's prices for this course (D-119).
 *
 * This replaces a read-only summary that said the price was an administrator's decision. The
 * Instructor now sets the full-course price and each section's price here, and that is the only
 * place a price is edited: every other surface links back here instead of keeping its own copy.
 *
 * A change to a course that is already live is confirmed, because it reaches the store the moment
 * it is saved. Requests already waiting for payment keep the price they were quoted — the server
 * snapshots it — and the confirmation says so.
 */
export function CoursePricingEditor({
  course,
  labels,
  busy,
  onSave,
  onToggleListing,
}: {
  course: CourseWire;
  labels: PriceLabels;
  busy: boolean;
  /** Saves one price. `sectionID` null means the full-course price. */
  onSave: (sectionID: string | null, fils: number) => void;
  /** Lists or withdraws one priced Section for sale on its own. */
  onToggleListing?: (sectionID: string, listed: boolean) => void;
}) {
  const { locale } = useLocale();
  const live = Boolean(course.live_revision_id || course.live_revision?.id);
  const revision = course.editable_revision ?? course.live_revision;
  const sections = revision?.sections ?? [];
  const [pending, setPending] = useState<PendingChange | null>(null);

  const request = (change: PendingChange) => {
    if (live) {
      setPending(change);
      return;
    }
    onSave(change.sectionID, change.fils);
  };

  const priced = sections.filter((section) => typeof section.price_minor_units === "number");
  const sum = priced.reduce((total, section) => total + (section.price_minor_units ?? 0), 0);

  return (
    <div className="space-y-4" data-testid="course-pricing-editor">
      <p className="max-w-[70ch] text-sm text-muted-foreground">{live ? labels.ownerLive : labels.ownerDraft}</p>
      <div className="rounded-lg border border-border bg-card shadow-sm">
        <div className="border-b border-border px-[18px] py-3.5">
          <h3 className="font-display text-base font-bold text-foreground">{labels.fullCourse}</h3>
        </div>
        <div className="space-y-4 p-[18px]">
          <PriceRow
            testID="course-price"
            label={labels.courseLabel}
            hint={labels.courseHint}
            value={course.price_minor_units ?? null}
            busy={busy}
            labels={labels}
            onSubmit={(fils) =>
              request({ sectionID: null, title: labels.courseLabel, fils, previous: course.price_minor_units ?? null })
            }
          />
          {priced.length > 0 ? (
            <p className="flex items-start gap-2.5 rounded-md bg-muted px-3.5 py-3 text-sm text-gx-ink-800 dark:text-foreground">
              <Info className="mt-0.5 size-[18px] shrink-0 text-gx-ink-600" aria-hidden />
              <span>{labels.sectionsSum.replace("{sum}", formatFils(sum, locale))}</span>
            </p>
          ) : null}
        </div>
      </div>

      {sections.length > 0 ? (
        <div className="min-w-0 rounded-lg border border-border bg-card shadow-sm">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-[18px] py-3.5">
            <h3 className="font-display text-base font-bold text-foreground">{labels.sectionsForSale}</h3>
            <p className="text-sm text-muted-foreground">{labels.sectionsHint}</p>
          </div>
          {/* A table from md up; on a phone each Section stacks into its own block so the price
              field and the sale switch stay on screen instead of scrolling the page sideways. */}
          <div className="md:overflow-x-auto">
            {/* Explicit roles: below md the rows are laid out as blocks and grids, which can strip the
                native table semantics in some screen readers. */}
            <table role="table" className="w-full text-sm max-md:block">
              <thead role="rowgroup" className="max-md:hidden">
                <tr role="row" className="border-b border-border text-start text-xs font-semibold text-muted-foreground">
                  <th role="columnheader" scope="col" className="px-[18px] py-2.5 text-start font-semibold">{labels.colSection}</th>
                  <th role="columnheader" scope="col" className="px-3 py-2.5 text-start font-semibold">{labels.colLessons}</th>
                  <th role="columnheader" scope="col" className="px-3 py-2.5 text-start font-semibold">{labels.colPrice}</th>
                  <th role="columnheader" scope="col" className="px-[18px] py-2.5 text-start font-semibold">{labels.colForSale}</th>
                </tr>
              </thead>
              <tbody role="rowgroup" className="max-md:block">
                {sections.map((section, index) => {
                  const title =
                    (locale === "ar" ? section.title_ar : section.title_en)?.trim() || `${labels.sectionFallback} ${index + 1}`;
                  return (
                    <tr role="row"
                      key={section.id}
                      className="border-b border-border last:border-b-0 even:bg-muted/40 max-md:grid max-md:grid-cols-[1fr_auto] max-md:items-center max-md:gap-x-3 max-md:gap-y-2 max-md:px-4 max-md:py-3"
                    >
                      <th role="rowheader" scope="row" className="px-[18px] py-3 text-start font-semibold text-foreground max-md:p-0">
                        <bdi>{title}</bdi>
                      </th>
                      <td role="cell" className="px-3 py-3 text-foreground max-md:p-0 max-md:text-end max-md:text-muted-foreground">
                        <span className="md:hidden">{labels.colLessons}: </span>
                        {(section.lessons ?? []).length}
                      </td>
                      <td role="cell" className="px-3 py-2 max-md:col-span-2 max-md:p-0">
                        <PriceRow
                          testID={`section-price-${section.id}`}
                          label={title}
                          compact
                          value={section.price_minor_units ?? null}
                          busy={busy}
                          labels={labels}
                          onSubmit={(fils) =>
                            request({ sectionID: section.id, title, fils, previous: section.price_minor_units ?? null })
                          }
                        />
                      </td>
                      <td role="cell" className="px-[18px] py-3 max-md:col-span-2 max-md:p-0">
                        {onToggleListing ? (
                          <SellSeparately
                            testID={`section-listing-${section.id}`}
                            title={title}
                            listed={Boolean(section.listed_for_sale)}
                            priced={section.price_minor_units != null}
                            busy={busy}
                            labels={labels}
                            onChange={(listed) => onToggleListing(section.id, listed)}
                          />
                        ) : null}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      ) : null}

      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => {
          if (!open) setPending(null);
        }}
        title={labels.confirmTitle}
        body={
          pending
            ? `${pending.title}: ${formatFils(pending.previous, locale)} → ${formatFils(pending.fils, locale)}. ${labels.confirmBody}`
            : ""
        }
        confirmLabel={labels.confirmAccept}
        cancelLabel={labels.confirmCancel}
        tone="default"
        busy={busy}
        onConfirm={() => {
          const change = pending;
          setPending(null);
          if (change) onSave(change.sectionID, change.fils);
        }}
        testID="price-confirm"
      />
    </div>
  );
}

function PriceRow({
  testID,
  label,
  hint,
  compact = false,
  value,
  busy,
  labels,
  onSubmit,
}: {
  testID: string;
  label: string;
  hint?: string;
  /** A table cell: the row names the section, so the label and current price are for assistive technology. */
  compact?: boolean;
  value: number | null;
  busy: boolean;
  labels: PriceLabels;
  onSubmit: (fils: number) => void;
}) {
  const { locale } = useLocale();
  const inputID = useId();
  const errorID = useId();
  const initial = filsToKwdInput(value);
  const [draft, setDraft] = useState(initial);
  const [touched, setTouched] = useState(false);

  // A saved price comes back from the server; show it, not the stale typed text.
  useEffect(() => {
    setDraft(initial);
    setTouched(false);
  }, [initial]);

  const parsed = parseKwdToFils(draft);
  const invalid = touched && draft.trim() !== "" && parsed === null;
  const unchanged = parsed !== null && parsed === value;

  const field = (
    <div className="flex items-center gap-2">
      <input
        id={inputID}
        dir="ltr"
        inputMode="decimal"
        autoComplete="off"
        className="h-10 w-32 rounded-md border border-input bg-background px-3 text-end font-mono text-base"
        value={draft}
        placeholder="0.000"
        aria-invalid={invalid}
        aria-describedby={invalid ? errorID : undefined}
        onChange={(event) => setDraft(event.target.value)}
        onBlur={() => setTouched(true)}
      />
      <span className="text-sm text-muted-foreground">{locale === "ar" ? "د.ك" : "KWD"}</span>
      <Button type="submit" variant="outline" size="sm" disabled={busy || parsed === null || unchanged}>
        {labels.save}
      </Button>
    </div>
  );
  const current = (
    <p className={compact ? "sr-only" : "text-xs text-muted-foreground"} data-testid={`${testID}-current`}>
      {labels.current}: <bdi>{formatFils(value, locale)}</bdi>
    </p>
  );

  return (
    <form
      className={compact ? "flex flex-wrap items-center gap-x-3 gap-y-1.5" : "flex flex-col items-start gap-1.5"}
      data-testid={testID}
      onSubmit={(event) => {
        event.preventDefault();
        setTouched(true);
        if (parsed !== null && !unchanged) onSubmit(parsed);
      }}
    >
      <label htmlFor={inputID} className={compact ? "sr-only" : "block text-sm font-semibold text-foreground"}>
        <bdi>{label}</bdi>
      </label>
      {field}
      {hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
      {current}
      {invalid ? (
        <p id={errorID} role="alert" className="w-full text-xs font-semibold text-destructive">
          {labels.invalid}
        </p>
      ) : null}
    </form>
  );
}

function SellSeparately({
  testID,
  title,
  listed,
  priced,
  busy,
  labels,
  onChange,
}: {
  testID: string;
  title: string;
  listed: boolean;
  priced: boolean;
  busy: boolean;
  labels: PriceLabels;
  onChange: (listed: boolean) => void;
}) {
  const inputID = useId();
  const hintID = useId();
  // Withdrawing stays possible without a price; listing needs one.
  const disabled = busy || (!listed && !priced);
  return (
    <div className="flex items-center gap-2 ps-0.5" data-testid={testID}>
      <input
        id={inputID}
        type="checkbox"
        role="switch"
        aria-checked={listed}
        className="h-5 w-9 shrink-0 cursor-pointer appearance-none rounded-full bg-gx-ink-300 bg-[radial-gradient(circle,white_7px,transparent_7.5px)] bg-[length:20px_20px] bg-[position:left_center] bg-no-repeat transition-[background-position,background-color] checked:bg-primary checked:bg-[position:right_center] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50 rtl:bg-[position:right_center] rtl:checked:bg-[position:left_center]"
        checked={listed}
        disabled={disabled}
        aria-describedby={!priced ? hintID : undefined}
        onChange={(event) => onChange(event.target.checked)}
      />
      <label htmlFor={inputID} className="text-sm text-foreground md:sr-only">
        {labels.sellSeparately}
        <span className="sr-only">
          {" "}
          — <bdi>{title}</bdi>
        </span>
      </label>
      {!priced ? (
        <span id={hintID} className="text-xs text-muted-foreground">
          {labels.sellSeparatelyNeedsPrice}
        </span>
      ) : null}
    </div>
  );
}
