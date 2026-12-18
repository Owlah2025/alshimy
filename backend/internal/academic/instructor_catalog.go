package academic

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Instructor academic self-service (D-119 item 7).
//
// An Instructor who cannot find their university or subject adds it and uses
// it immediately; there is no request queue in front of it. The same database
// rules that protect the Admin catalogue apply (unique slugs, codes and
// titles), an exact-name duplicate is refused with the existing entry attached
// so the studio can offer it instead, and every creation is audited with the
// INSTRUCTOR role, which the Admin Activity Center flags for review afterwards.

var (
	// ErrInstructorIneligible refuses a caller that is not an active Instructor.
	ErrInstructorIneligible = errors.New("an active instructor is required")
	// ErrDuplicateInstitution refuses a second institution with the same name.
	ErrDuplicateInstitution = errors.New("an institution with this name already exists")
)

// DuplicateInstitutionError carries the existing Institution so the caller can
// offer it instead of failing.
type DuplicateInstitutionError struct {
	Existing *Institution
}

func (e *DuplicateInstitutionError) Error() string { return ErrDuplicateInstitution.Error() }
func (e *DuplicateInstitutionError) Unwrap() error { return ErrDuplicateInstitution }

type InstructorCreateInstitutionRequest struct {
	InstructorAccountID string
	NameAr              string
	NameEn              string
	// CountryCode defaults to KW, where GradeX operates.
	CountryCode string
	// MaxAcademicLevel is stated by the Instructor (1..12). D-091: a level
	// bound is never assumed.
	MaxAcademicLevel   int
	HasFoundationStage bool
}

type InstructorCreateSubjectRequest struct {
	InstructorAccountID string
	InstitutionID       string
	TitleAr             string
	TitleEn             string
	OfficialCode        *string
}

const instructorCatalogLockKey = "gradex.academic.instructor-institution-create"

func instructorActor(accountID string) actor {
	return actor{AccountID: accountID, Descriptor: accountID, Role: "INSTRUCTOR"}
}

// lockActiveInstructor proves, inside the transaction, that the caller is an
// active Instructor, and holds that fact until commit.
func lockActiveInstructor(ctx context.Context, tx pgx.Tx, accountID string) error {
	if strings.TrimSpace(accountID) == "" {
		return ErrInstructorIneligible
	}
	var role, status string
	err := tx.QueryRow(ctx, `SELECT role::text, status::text FROM accounts WHERE id = $1::uuid FOR SHARE`, accountID).Scan(&role, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInstructorIneligible
	}
	if err != nil {
		return fmt.Errorf("reading instructor account: %w", err)
	}
	if role != "INSTRUCTOR" || status != "ACTIVE" {
		return ErrInstructorIneligible
	}
	return nil
}

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// slugBase derives a URL slug from the English name. Slugs are identity and
// never edited later, so they are made once, here, from what the Instructor
// typed.
func slugBase(nameEn string) string {
	base := strings.Trim(slugNonAlnum.ReplaceAllString(strings.ToLower(nameEn), "-"), "-")
	if len(base) > 70 {
		base = strings.Trim(base[:70], "-")
	}
	if len(base) < 2 {
		base = "institution"
	}
	return base
}

func normalizedName(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(value)), " ")
}

// InstructorCreateInstitution adds a university immediately (D-119).
func (r *Repository) InstructorCreateInstitution(ctx context.Context, req InstructorCreateInstitutionRequest) (*Institution, error) {
	if err := validateBilingualName(req.NameAr, req.NameEn); err != nil {
		return nil, err
	}
	country := strings.ToUpper(strings.TrimSpace(req.CountryCode))
	if country == "" {
		country = "KW"
	}
	if len(country) != 2 || req.MaxAcademicLevel < 1 || req.MaxAcademicLevel > 12 ||
		len([]rune(strings.TrimSpace(req.NameAr))) > 200 || len([]rune(strings.TrimSpace(req.NameEn))) > 200 {
		return nil, ErrInvalidInput
	}
	act := instructorActor(req.InstructorAccountID)

	var created *Institution
	err := r.ExecTx(ctx, func(tx pgx.Tx) error {
		if err := lockActiveInstructor(ctx, tx, req.InstructorAccountID); err != nil {
			return err
		}
		// Serialize Instructor-created institutions so two people typing the
		// same new university cannot both create it.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, instructorCatalogLockKey); err != nil {
			return fmt.Errorf("serializing institution creation: %w", err)
		}
		existing, err := scanInstitution(tx.QueryRow(ctx, `
			SELECT `+institutionColumns+` FROM institutions
			WHERE retired_at IS NULL
			  AND (lower(regexp_replace(trim(name_en), '\s+', ' ', 'g')) = $1
			    OR regexp_replace(trim(name_ar), '\s+', ' ', 'g') = $2)
			ORDER BY created_at LIMIT 1`,
			normalizedName(req.NameEn), strings.Join(strings.Fields(req.NameAr), " ")))
		if err == nil {
			return &DuplicateInstitutionError{Existing: existing}
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("checking for an existing institution: %w", err)
		}

		base := slugBase(req.NameEn)
		slug := base
		for n := 2; ; n++ {
			var taken bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM institutions WHERE slug = $1)`, slug).Scan(&taken); err != nil {
				return fmt.Errorf("checking institution slug: %w", err)
			}
			if !taken {
				break
			}
			if n > 50 {
				return ErrSlugTaken
			}
			slug = fmt.Sprintf("%s-%d", base, n)
		}

		institution, err := scanInstitution(tx.QueryRow(ctx, `
			INSERT INTO institutions (country_code, slug, name_ar, name_en, max_academic_level, has_foundation_stage)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING `+institutionColumns,
			country, slug, strings.TrimSpace(req.NameAr), strings.TrimSpace(req.NameEn),
			req.MaxAcademicLevel, req.HasFoundationStage))
		if err != nil {
			return classifyConstraint(err)
		}
		created = institution
		return writeAudit(ctx, tx, auditRequest{
			Actor: act, Action: "ACADEMIC_INSTITUTION_CREATED",
			TargetType: "ACADEMIC_INSTITUTION", TargetID: institution.ID,
			Reason: "Academic Institution created by an Instructor",
			Metadata: map[string]any{
				"slug": institution.Slug, "country_code": institution.CountryCode,
				"max_academic_level": institution.MaxAcademicLevel,
				"name_en":            institution.NameEn, "name_ar": institution.NameAr,
				"created_by_role": "INSTRUCTOR",
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// InstructorCreateSubject adds a Subject to an existing, unretired Institution
// immediately (D-119), through the one canonical Subject creation command.
func (r *Repository) InstructorCreateSubject(ctx context.Context, req InstructorCreateSubjectRequest) (*Subject, error) {
	if strings.TrimSpace(req.InstitutionID) == "" {
		return nil, ErrNotFound
	}
	if len([]rune(strings.TrimSpace(req.TitleAr))) > 200 || len([]rune(strings.TrimSpace(req.TitleEn))) > 200 {
		return nil, ErrInvalidInput
	}
	command, err := validateCreateSubjectRequest(CreateSubjectRequest{
		Actor:         Actor{AdminAccountID: req.InstructorAccountID, ActorDescriptor: req.InstructorAccountID},
		InstitutionID: req.InstitutionID, OfficialCode: req.OfficialCode,
		TitleAr: req.TitleAr, TitleEn: req.TitleEn,
	})
	if err != nil {
		if errors.Is(err, ErrAdminRequired) {
			return nil, ErrInstructorIneligible
		}
		return nil, err
	}
	command.actor = instructorActor(req.InstructorAccountID)
	command.reason = "Academic Subject created by an Instructor"

	var created *Subject
	err = r.ExecTx(ctx, func(tx pgx.Tx) error {
		if err := lockActiveInstructor(ctx, tx, req.InstructorAccountID); err != nil {
			return err
		}
		var err error
		created, err = r.createSubjectTx(ctx, tx, command)
		return err
	})
	if err != nil {
		return nil, r.describeSubjectConflict(ctx, err, req.InstitutionID, command.code, req.TitleAr, req.TitleEn)
	}
	return created, nil
}
