"use client";

import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import {
  createAuthoringInstitution,
  createAuthoringSubject,
  getAuthoringSubject,
  listAuthoringInstitutions,
  programName,
  searchAuthoringSubjects,
  subjectContext,
  subjectLabel,
  type AuthoringSubject,
  type InstitutionOption,
} from "@/lib/api/authoring-academic";
import { describeApiError } from "@/lib/api/api-error";
import { currentCSRFToken } from "@/lib/identity/session";
import { useLocale } from "@/lib/i18n/locale-provider";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";

/**
 * University → Subject selection for Academic Course authoring (T4-B).
 *
 * The Instructor flow is deliberately University then Subject, NOT University →
 * College → Department → Program → Subject. An Instructor knows the Subject they
 * teach; the Academic Catalog derives everything else. Asking for the Program
 * first would also recreate the duplicate-Subject problem the redesign exists to
 * remove, because the same canonical Subject serves several Programs.
 *
 * No identifier is ever shown. A Subject is recognised by its official code and
 * title, and the College/Department line is descriptive context, never a step.
 */

export type AcademicSubjectSelection = {
  institutionID: string;
  subject: AuthoringSubject;
};

const SEARCH_DEBOUNCE_MS = 250;

export function AcademicSubjectPicker({
  onChange,
  onInstitutionChange,
  initialInstitutionID,
  initialSubjectID,
  disabled = false,
  idPrefix = "new-course",
}: {
  onChange: (selection: AcademicSubjectSelection | null) => void;
  onInstitutionChange?: (institutionID: string) => void;
  /** @deprecated D-119 removed subject requests; the picker adds the subject itself. */
  onRequestMissing?: () => void;
  initialInstitutionID?: string;
  initialSubjectID?: string;
  disabled?: boolean;
  idPrefix?: string;
}) {
  const { locale, t } = useLocale();
  const isAr = locale === "ar";
  const copy = t.instructor.picker;

  const [institutions, setInstitutions] = useState<InstitutionOption[]>([]);
  const [institutionID, setInstitutionID] = useState(initialInstitutionID ?? "");
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<AuthoringSubject[]>([]);
  const [selected, setSelected] = useState<AuthoringSubject | null>(null);
  const [searching, setSearching] = useState(false);
  const [searched, setSearched] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // The picker owns no Course state. It reports a selection upward and the
  // parent decides what to do with it.
  const report = onChange;
  const reportRef = useRef(report);
  reportRef.current = report;
  const institutionReportRef = useRef(onInstitutionChange);
  institutionReportRef.current = onInstitutionChange;

  useEffect(() => {
    listAuthoringInstitutions(locale)
      .then((options) => {
        setInstitutions(options);
        // Only preselect when there is genuinely one choice. This is not a
        // Kuwait University special case: it is "one option needs no decision",
        // and a second Institution in the catalog restores the selector.
        setInstitutionID((current) => current || (options.length === 1 ? options[0].id : ""));
      })
      .catch(() =>
        setError(copy.universityFailed),
      );
  }, [copy.universityFailed, locale]);

  useEffect(() => {
    institutionReportRef.current?.(institutionID);
  }, [institutionID]);

  // Restore a Course's stored Subject without making the Instructor search for
  // something they already chose.
  useEffect(() => {
    if (!initialInstitutionID || !initialSubjectID) return;
    getAuthoringSubject({ institutionID: initialInstitutionID, subjectID: initialSubjectID, locale })
      .then((subject) => {
        if (!subject) return;
        setSelected(subject);
        reportRef.current({ institutionID: initialInstitutionID, subject });
      })
      .catch(() => {
        /* A Subject that cannot be read is reported by the parent surface. */
      });
  }, [initialInstitutionID, initialSubjectID, locale]);

  useEffect(() => {
    if (!institutionID || query.trim().length === 0) {
      setResults([]);
      setSearched(false);
      return;
    }
    setSearching(true);
    const handle = setTimeout(() => {
      searchAuthoringSubjects({ institutionID, query, locale })
        .then((found) => {
          setResults(found);
          setSearched(true);
          setError(null);
        })
        .catch(() => setError(copy.searchFailed))
        .finally(() => setSearching(false));
    }, SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(handle);
  }, [institutionID, query, locale, copy.searchFailed]);

  const choose = (subject: AuthoringSubject) => {
    setSelected(subject);
    setResults([]);
    setQuery("");
    setSearched(false);
    report({ institutionID, subject });
  };

  const clear = () => {
    setSelected(null);
    report(null);
  };

  return (
    <div className="space-y-4" data-testid={`${idPrefix}-academic-picker`}>
      <Field label={copy.universityLabel} htmlFor={`${idPrefix}-institution`}>
        <Select
          id={`${idPrefix}-institution`}
          value={institutionID}
          onChange={(event) => {
            setInstitutionID(event.target.value);
            // The Subject belongs to the Institution, so changing the University
            // invalidates any Subject already chosen.
            clear();
          }}
          disabled={disabled || institutions.length === 0}
          data-testid={`${idPrefix}-institution`}
        >
          <option value="">{copy.universityPlaceholder}</option>
          {institutions.map((institution) => (
            <option key={institution.id} value={institution.id}>
              {isAr ? institution.name_ar : institution.name_en}
            </option>
          ))}
        </Select>
      </Field>
      {!disabled ? (
        <AddInstitution
          idPrefix={idPrefix}
          onReady={(institution, existed) => {
            setInstitutions((current) =>
              current.some((option) => option.id === institution.id) ? current : [...current, institution],
            );
            setInstitutionID(institution.id);
            clear();
            setError(existed ? copy.addExisting : null);
          }}
        />
      ) : null}

      {selected ? (
        <div
          data-testid={`${idPrefix}-selected-subject`}
          className="space-y-3 rounded-lg border border-border bg-card p-4"
        >
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <p
                className="font-display text-sm font-bold text-foreground"
                data-testid={`${idPrefix}-selected-subject-label`}
              >
                {/* A Latin subject code sits inside an Arabic title here more often than not. */}
                <bdi>{subjectLabel(selected, locale)}</bdi>
              </p>
              {subjectContext(selected, locale) && (
                <p
                  className="mt-0.5 text-xs text-muted-foreground"
                  data-testid={`${idPrefix}-selected-subject-context`}
                >
                  <bdi>{subjectContext(selected, locale)}</bdi>
                </p>
              )}
            </div>
            {!disabled && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={clear}
                data-testid={`${idPrefix}-change-subject`}
                className="shrink-0"
              >
                {copy.change}
              </Button>
            )}
          </div>
          <AutomaticAudience subject={selected} idPrefix={idPrefix} />
        </div>
      ) : (
        <Field label={copy.subjectLabel} htmlFor={`${idPrefix}-subject-search`}>
          <Input
            id={`${idPrefix}-subject-search`}
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            disabled={disabled || !institutionID}
            placeholder={copy.subjectSearchPlaceholder}
            data-testid={`${idPrefix}-subject-search`}
          />
        </Field>
      )}

      {searching && (
        <p
          role="status"
          className="text-sm text-muted-foreground"
          data-testid={`${idPrefix}-subject-searching`}
        >
          {copy.searching}
        </p>
      )}

      {!selected && results.length > 0 && (
        <ul
          className="divide-y divide-border overflow-hidden rounded-lg border border-border"
          data-testid={`${idPrefix}-subject-results`}
        >
          {results.map((subject) => (
            <li key={subject.id}>
              <button
                type="button"
                onClick={() => choose(subject)}
                data-testid={`${idPrefix}-subject-result`}
                className="w-full px-3 py-2.5 text-start hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
              >
                <span className="block text-sm font-semibold text-foreground">
                  <bdi>{subjectLabel(subject, locale)}</bdi>
                </span>
                {subjectContext(subject, locale) && (
                  <span className="mt-0.5 block text-xs text-muted-foreground">
                    <bdi>{subjectContext(subject, locale)}</bdi>
                  </span>
                )}
              </button>
            </li>
          ))}
        </ul>
      )}

      {!selected && searched && !searching && results.length === 0 && (
        <div className="space-y-2" data-testid={`${idPrefix}-subject-empty`}>
          <p className="text-sm text-muted-foreground">{copy.noMatch}</p>
          {/* D-119: the Instructor adds the missing subject and uses it at once. */}
          {institutionID && !disabled ? (
            <AddSubject
              idPrefix={idPrefix}
              institutionID={institutionID}
              onReady={(subject, existed) => {
                choose(subject);
                setError(existed ? copy.addExisting : null);
              }}
            />
          ) : null}
        </div>
      )}

      {error && (
        <p
          role="alert"
          className="text-sm font-medium text-destructive"
          data-testid={`${idPrefix}-academic-error`}
        >
          {error}
        </p>
      )}
    </div>
  );
}

/**
 * The inferred audience, read-only in T4-B.
 *
 * This is derived from the Academic Catalog every time it is displayed and is
 * never persisted: zero `course_program_targets` rows remains the automatic
 * state, and writing rows to render a preview would silently convert every
 * Course into having an explicit override. Choosing a narrower audience is T4-C.
 */
function AutomaticAudience({ subject, idPrefix }: { subject: AuthoringSubject; idPrefix: string }) {
  const { locale, t } = useLocale();
  const copy = t.instructor.picker;

  if (subject.programs.length === 0) {
    // A Subject with no Curriculum mapping is a legitimate Course Subject. The
    // honest statement is that the catalog maps no Program to it — not that the
    // Course has no audience, and not an invented association.
    return (
      <p className="text-xs text-muted-foreground" data-testid={`${idPrefix}-audience-empty`}>
        {copy.audienceEmpty}
      </p>
    );
  }

  return (
    <div data-testid={`${idPrefix}-audience`}>
      <p className="font-display text-[11px] font-bold uppercase tracking-wide text-muted-foreground">
        {copy.audienceTitle}
      </p>
      <ul className="mt-1 space-y-0.5">
        {subject.programs.map((program) => (
          <li
            key={program.program_id}
            className="text-xs text-muted-foreground"
            data-testid={`${idPrefix}-audience-program`}
          >
            <bdi>{programName(program, locale)}</bdi>
            {/*
              Placement appears only where the Curriculum mapping carries it.
              Kuwait University publishes a study plan for Computer Science and
              Data Science & AI but not for the other launch Programs, so this is
              frequently absent and is never derived from the Subject code.
            */}
            {program.recommended_level !== undefined && (
              <span> {`\u2014 ${copy.level} ${program.recommended_level}`}</span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Reads the session CSRF token or reports why it is missing. */
function csrfOrError(missing: string): { csrf: string } | { error: string } {
  const csrf = currentCSRFToken();
  return csrf ? { csrf } : { error: missing };
}

/**
 * The add-university and add-subject panels sit inside the new-course form, and a form element nested
 * in another is invalid: the browser submitted the outer one natively and reloaded the page, losing
 * everything typed. They are groups instead, so Enter in one of their text fields is handled here
 * and never reaches the course form around them.
 */
function submitOnEnter(event: KeyboardEvent<HTMLElement>, submit: () => Promise<void>): void {
  if (event.key !== "Enter" || !(event.target instanceof HTMLInputElement)) return;
  event.preventDefault();
  event.stopPropagation();
  void submit();
}

/**
 * Adds a university that is not in the catalogue yet (D-119). The number of study years is asked,
 * never assumed (D-091). If the name already exists, the existing university is selected instead.
 */
function AddInstitution({
  idPrefix,
  onReady,
}: {
  idPrefix: string;
  onReady: (institution: InstitutionOption, existed: boolean) => void;
}) {
  const { locale, t } = useLocale();
  const copy = t.instructor.picker;
  const formID = useId();
  const [open, setOpen] = useState(false);
  const [nameAr, setNameAr] = useState("");
  const [nameEn, setNameEn] = useState("");
  const [years, setYears] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  const submit = async () => {
    const level = Number.parseInt(years, 10);
    if (!nameAr.trim() || !nameEn.trim() || !(level >= 1 && level <= 12)) {
      setMessage(copy.addInvalid);
      return;
    }
    const token = csrfOrError(copy.sessionExpired);
    if ("error" in token) {
      setMessage(token.error);
      return;
    }
    setBusy(true);
    setMessage(null);
    try {
      const outcome = await createAuthoringInstitution({
        locale, csrf: token.csrf, nameAr: nameAr.trim(), nameEn: nameEn.trim(), maxAcademicLevel: level,
      });
      const institution = outcome.created ? outcome.value : outcome.existing;
      onReady(institution, !outcome.created);
      setOpen(false);
      setNameAr("");
      setNameEn("");
      setYears("");
    } catch (cause) {
      setMessage(describeApiError(cause, locale));
    } finally {
      setBusy(false);
    }
  };

  if (!open) {
    return (
      <Button type="button" variant="link" size="sm" onClick={() => setOpen(true)} data-testid={`${idPrefix}-add-university`}>
        {copy.addUniversity}
      </Button>
    );
  }
  return (
    <div
      role="group"
      aria-labelledby={`${formID}-title`}
      onKeyDown={(event) => submitOnEnter(event, submit)}
      className="space-y-3 rounded-lg border border-border bg-card p-4"
      data-testid={`${idPrefix}-add-university-form`}
    >
      <p id={`${formID}-title`} className="font-display text-sm font-bold text-foreground">{copy.addUniversity}</p>
      <p className="text-xs text-muted-foreground">{copy.addUniversityLead}</p>
      <Field label={copy.nameAr} htmlFor={`${formID}-ar`}>
        <Input id={`${formID}-ar`} dir="rtl" value={nameAr} maxLength={200} onChange={(e) => setNameAr(e.target.value)} />
      </Field>
      <Field label={copy.nameEn} htmlFor={`${formID}-en`}>
        <Input id={`${formID}-en`} dir="ltr" value={nameEn} maxLength={200} onChange={(e) => setNameEn(e.target.value)} />
      </Field>
      <Field label={copy.studyYears} htmlFor={`${formID}-years`}>
        <Select id={`${formID}-years`} value={years} onChange={(e) => setYears(e.target.value)}>
          <option value="">{copy.studyYearsPlaceholder}</option>
          {[1, 2, 3, 4, 5, 6, 7, 8].map((value) => (
            <option key={value} value={value}>{value}</option>
          ))}
        </Select>
      </Field>
      {message ? <p role="alert" className="text-sm font-medium text-destructive">{message}</p> : null}
      <div className="flex flex-wrap gap-2">
        <Button type="button" size="sm" disabled={busy} onClick={() => void submit()}>{copy.addUniversitySubmit}</Button>
        <Button type="button" size="sm" variant="outline" onClick={() => setOpen(false)}>{copy.cancel}</Button>
      </div>
    </div>
  );
}

/**
 * Adds a subject the university's catalogue does not carry yet (D-119). A matching code or title
 * selects the existing subject instead of creating a duplicate.
 */
function AddSubject({
  idPrefix,
  institutionID,
  onReady,
}: {
  idPrefix: string;
  institutionID: string;
  onReady: (subject: AuthoringSubject, existed: boolean) => void;
}) {
  const { locale, t } = useLocale();
  const copy = t.instructor.picker;
  const formID = useId();
  const [open, setOpen] = useState(false);
  const [titleAr, setTitleAr] = useState("");
  const [titleEn, setTitleEn] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  const submit = async () => {
    if (!titleAr.trim() || !titleEn.trim()) {
      setMessage(copy.addInvalid);
      return;
    }
    const token = csrfOrError(copy.sessionExpired);
    if ("error" in token) {
      setMessage(token.error);
      return;
    }
    setBusy(true);
    setMessage(null);
    try {
      const outcome = await createAuthoringSubject({
        locale, csrf: token.csrf, institutionID, titleAr: titleAr.trim(), titleEn: titleEn.trim(), officialCode: code,
      });
      const id = outcome.created ? outcome.value.id : outcome.existing.id;
      const subject = await getAuthoringSubject({ institutionID, subjectID: id, locale });
      if (!subject) throw new Error(copy.addFailed);
      onReady(subject, !outcome.created);
      setOpen(false);
    } catch (cause) {
      setMessage(describeApiError(cause, locale));
    } finally {
      setBusy(false);
    }
  };

  if (!open) {
    return (
      <Button type="button" variant="outline" size="sm" onClick={() => setOpen(true)} data-testid={`${idPrefix}-add-subject`}>
        {copy.addSubject}
      </Button>
    );
  }
  return (
    <div
      role="group"
      aria-labelledby={`${formID}-title`}
      onKeyDown={(event) => submitOnEnter(event, submit)}
      className="space-y-3 rounded-lg border border-border bg-card p-4"
      data-testid={`${idPrefix}-add-subject-form`}
    >
      <p id={`${formID}-title`} className="font-display text-sm font-bold text-foreground">{copy.addSubject}</p>
      <p className="text-xs text-muted-foreground">{copy.addSubjectLead}</p>
      <Field label={copy.subjectTitleAr} htmlFor={`${formID}-ar`}>
        <Input id={`${formID}-ar`} dir="rtl" value={titleAr} maxLength={200} onChange={(e) => setTitleAr(e.target.value)} />
      </Field>
      <Field label={copy.subjectTitleEn} htmlFor={`${formID}-en`}>
        <Input id={`${formID}-en`} dir="ltr" value={titleEn} maxLength={200} onChange={(e) => setTitleEn(e.target.value)} />
      </Field>
      <Field label={copy.subjectCode} htmlFor={`${formID}-code`}>
        <Input id={`${formID}-code`} dir="ltr" value={code} maxLength={40} placeholder="0410-101" onChange={(e) => setCode(e.target.value)} />
      </Field>
      {message ? <p role="alert" className="text-sm font-medium text-destructive">{message}</p> : null}
      <div className="flex flex-wrap gap-2">
        <Button type="button" size="sm" disabled={busy} onClick={() => void submit()}>{copy.addSubjectSubmit}</Button>
        <Button type="button" size="sm" variant="outline" onClick={() => setOpen(false)}>{copy.cancel}</Button>
      </div>
    </div>
  );
}
