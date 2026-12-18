import { authenticatedRequest } from "./http";
import { ProblemError } from "./problem";

/**
 * Instructor academic reads for Subject-first Course authoring (D-091 §9, T4-B),
 * plus the D-119 self-service creates.
 *
 * These call the Instructor's own `/authoring/academic/*` projection, which sits
 * behind content-management authority. Since D-119 an Instructor may add a
 * missing university or subject and use it immediately; nothing here edits,
 * retires, merges, or maps catalogue entries — those stay with administrators,
 * who review new entries afterwards.
 *
 * Nothing here hardcodes a university. Kuwait University is the only launch
 * Institution, but it arrives as data.
 */

export type InstitutionOption = {
  id: string;
  name_ar: string;
  name_en: string;
  country_code: string;
};

export type SubjectProgramAssociation = {
  program_id: string;
  name_ar: string;
  name_en: string;
  /**
   * Present only where the Academic Catalog actually carries placement. Kuwait
   * University publishes a suggested study plan for Computer Science and Data
   * Science & AI but not for the other launch Programs, so these are frequently
   * absent and must never be filled in from a course number.
   */
  recommended_level?: number;
  recommended_semester?: number;
};

export type AuthoringSubject = {
  id: string;
  official_code?: string;
  title_ar: string;
  title_en: string;
  unit_name_ar?: string;
  unit_name_en?: string;
  college_name_ar?: string;
  college_name_en?: string;
  /** The inferred audience. An empty array is a truthful answer, not an error. */
  programs: SubjectProgramAssociation[];
};

const base = "/authoring/academic";

export async function listAuthoringInstitutions(locale: "ar" | "en"): Promise<InstitutionOption[]> {
  const result = await authenticatedRequest<InstitutionOption[]>(`${base}/institutions`, "GET", locale);
  return result ?? [];
}

export async function searchAuthoringSubjects(input: {
  institutionID: string;
  query: string;
  locale: "ar" | "en";
}): Promise<AuthoringSubject[]> {
  const result = await authenticatedRequest<AuthoringSubject[]>(
    `${base}/institutions/${encodeURIComponent(input.institutionID)}/subjects?q=${encodeURIComponent(input.query)}`,
    "GET",
    input.locale,
  );
  return result ?? [];
}

export async function getAuthoringSubject(input: {
  institutionID: string;
  subjectID: string;
  locale: "ar" | "en";
}): Promise<AuthoringSubject | null> {
  return authenticatedRequest<AuthoringSubject>(
    `${base}/institutions/${encodeURIComponent(input.institutionID)}/subjects/${encodeURIComponent(input.subjectID)}`,
    "GET",
    input.locale,
  );
}

export type CreatedInstitution = InstitutionOption & { slug: string; max_academic_level: number };

/**
 * The result of a self-service create: either the new entry, or the existing one the server
 * found for the same name or code. An existing match is not an error to the Instructor — it is
 * the entry they were looking for.
 */
export type CreateOutcome<T> = { created: true; value: T } | { created: false; existing: T };

export async function createAuthoringInstitution(input: {
  locale: "ar" | "en";
  csrf: string;
  nameAr: string;
  nameEn: string;
  maxAcademicLevel: number;
}): Promise<CreateOutcome<CreatedInstitution>> {
  try {
    const created = await authenticatedRequest<CreatedInstitution>(`${base}/institutions`, "POST", input.locale, input.csrf, {
      name_ar: input.nameAr,
      name_en: input.nameEn,
      max_academic_level: input.maxAcademicLevel,
    });
    if (!created) throw new Error(input.locale === "ar" ? "لم يرجع الخادم الجامعة" : "No university returned");
    return { created: true, value: created };
  } catch (cause) {
    const existing = existingFrom<CreatedInstitution>(cause, "INSTITUTION_ALREADY_EXISTS", "existing_institution");
    if (existing) return { created: false, existing };
    throw cause;
  }
}

export async function createAuthoringSubject(input: {
  locale: "ar" | "en";
  csrf: string;
  institutionID: string;
  titleAr: string;
  titleEn: string;
  officialCode?: string;
}): Promise<CreateOutcome<{ id: string }>> {
  try {
    const created = await authenticatedRequest<{ id: string }>(
      `${base}/institutions/${encodeURIComponent(input.institutionID)}/subjects`,
      "POST",
      input.locale,
      input.csrf,
      {
        title_ar: input.titleAr,
        title_en: input.titleEn,
        ...(input.officialCode?.trim() ? { official_code: input.officialCode.trim() } : {}),
      },
    );
    if (!created) throw new Error(input.locale === "ar" ? "لم يرجع الخادم المادة" : "No subject returned");
    return { created: true, value: created };
  } catch (cause) {
    const existing = existingFrom<{ id: string }>(cause, "SUBJECT_ALREADY_EXISTS", "existing_subject");
    if (existing) return { created: false, existing };
    throw cause;
  }
}

function existingFrom<T>(cause: unknown, code: string, field: string): T | null {
  if (!(cause instanceof ProblemError)) return null;
  const problem = cause.problem as unknown as Record<string, unknown>;
  if (problem.code !== code) return null;
  const existing = problem[field];
  return existing && typeof existing === "object" ? (existing as T) : null;
}

/** Localized Subject title. The official code is language-neutral. */
export function subjectTitle(subject: AuthoringSubject, locale: "ar" | "en"): string {
  return locale === "ar" ? subject.title_ar : subject.title_en;
}

/**
 * The Subject as a human reads it: `0418-320 · Principles of Computer Systems`.
 * Never an identifier — an Instructor should not have to recognise a UUID.
 */
export function subjectLabel(subject: AuthoringSubject, locale: "ar" | "en"): string {
  const title = subjectTitle(subject, locale);
  return subject.official_code ? `${subject.official_code} · ${title}` : title;
}

/** Department · College, where the catalog knows them. Descriptive only. */
export function subjectContext(subject: AuthoringSubject, locale: "ar" | "en"): string {
  const unit = locale === "ar" ? subject.unit_name_ar : subject.unit_name_en;
  const college = locale === "ar" ? subject.college_name_ar : subject.college_name_en;
  return [unit, college].filter(Boolean).join(" · ");
}

export function programName(program: SubjectProgramAssociation, locale: "ar" | "en"): string {
  return locale === "ar" ? program.name_ar : program.name_en;
}
