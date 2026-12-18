package admin

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// auditSectionKeys are the metadata keys that name a Section identity.
var auditSectionKeys = []string{"section_id", "from_section_id", "to_section_id"}

func metadataString(metadata map[string]any, key string) string {
	if value, ok := metadata[key].(string); ok {
		return value
	}
	return ""
}

// auditCourseID is the Course an event is about: its target, or the Course its
// metadata names. The same rule as the Activity Center's Course filter.
func auditCourseID(event AuditEvent) string {
	if event.TargetType == "COURSE" {
		return event.TargetID
	}
	return metadataString(event.Metadata, "course_id")
}

func auditLessonID(event AuditEvent) string {
	if event.TargetType == "LESSON" {
		return event.TargetID
	}
	return metadataString(event.Metadata, "lesson_id")
}

func auditInstitutionID(event AuditEvent) string {
	if event.TargetType == "ACADEMIC_INSTITUTION" {
		return event.TargetID
	}
	return metadataString(event.Metadata, "institution_id")
}

func auditSubjectID(event AuditEvent) string {
	if event.TargetType == "ACADEMIC_SUBJECT" {
		return event.TargetID
	}
	return metadataString(event.Metadata, "subject_id")
}

func auditSectionIDs(event AuditEvent) []string {
	var ids []string
	if event.TargetType == "SECTION" && validUUID(event.TargetID) {
		ids = append(ids, event.TargetID)
	}
	for _, key := range auditSectionKeys {
		if id := metadataString(event.Metadata, key); validUUID(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// attachAuditContext resolves current names for the Courses, Lessons, Sections,
// universities and subjects a page of events names, in one set read per kind inside the viewer's
// transaction. Identifiers that are malformed or no longer resolve are left
// out; the row still renders from its own fields.
func attachAuditContext(ctx context.Context, tx pgx.Tx, events []AuditEvent) error {
	courseSet, lessonSet, sectionSet := map[string]bool{}, map[string]bool{}, map[string]bool{}
	institutionSet, subjectSet := map[string]bool{}, map[string]bool{}
	for _, event := range events {
		if id := auditInstitutionID(event); validUUID(id) {
			institutionSet[id] = true
		}
		if id := auditSubjectID(event); validUUID(id) {
			subjectSet[id] = true
		}
		if id := auditCourseID(event); validUUID(id) {
			courseSet[id] = true
		}
		if id := auditLessonID(event); validUUID(id) {
			lessonSet[id] = true
		}
		for _, id := range auditSectionIDs(event) {
			sectionSet[id] = true
		}
	}
	courses, err := auditTitles(ctx, tx, courseSet, `
		SELECT c.id::text, r.title_ar, r.title_en, ''
		FROM courses c
		JOIN LATERAL (
			SELECT title_ar, title_en FROM course_revisions r
			WHERE r.course_id = c.id
			ORDER BY (r.id = c.live_revision_id) DESC, r.revision_number DESC
			LIMIT 1
		) r ON TRUE
		WHERE c.id = ANY($1::uuid[])`)
	if err != nil {
		return fmt.Errorf("resolving audit Course titles: %w", err)
	}
	lessons, err := auditTitles(ctx, tx, lessonSet, `
		SELECT DISTINCT ON (l.lesson_identity_id) l.lesson_identity_id::text, l.title_ar, l.title_en, ''
		FROM course_lessons l
		JOIN course_sections s ON s.id = l.section_id
		JOIN course_revisions r ON r.id = s.revision_id
		WHERE l.lesson_identity_id = ANY($1::uuid[])
		ORDER BY l.lesson_identity_id, r.revision_number DESC`)
	if err != nil {
		return fmt.Errorf("resolving audit Lesson titles: %w", err)
	}
	sections, err := auditTitles(ctx, tx, sectionSet, `
		SELECT DISTINCT ON (s.section_identity_id) s.section_identity_id::text, s.title_ar, s.title_en, ''
		FROM course_sections s
		JOIN course_revisions r ON r.id = s.revision_id
		WHERE s.section_identity_id = ANY($1::uuid[])
		ORDER BY s.section_identity_id, r.revision_number DESC`)
	if err != nil {
		return fmt.Errorf("resolving audit Section titles: %w", err)
	}
	institutions, err := auditTitles(ctx, tx, institutionSet, `
		SELECT id::text, name_ar, name_en, '' FROM institutions WHERE id = ANY($1::uuid[])`)
	if err != nil {
		return fmt.Errorf("resolving audit university names: %w", err)
	}
	subjects, err := auditTitles(ctx, tx, subjectSet, `
		SELECT id::text, title_ar, title_en, COALESCE(official_code, '') FROM subjects WHERE id = ANY($1::uuid[])`)
	if err != nil {
		return fmt.Errorf("resolving audit subject titles: %w", err)
	}
	for index := range events {
		event := &events[index]
		var named AuditEventContext
		if title, ok := courses[auditCourseID(*event)]; ok {
			named.Course = title.entity(auditCourseID(*event))
		}
		if title, ok := lessons[auditLessonID(*event)]; ok {
			named.Lesson = title.entity(auditLessonID(*event))
		}
		if title, ok := institutions[auditInstitutionID(*event)]; ok {
			named.Institution = title.entity(auditInstitutionID(*event))
		}
		if title, ok := subjects[auditSubjectID(*event)]; ok {
			named.Subject = title.entity(auditSubjectID(*event))
		}
		for _, id := range auditSectionIDs(*event) {
			if title, ok := sections[id]; ok {
				if named.Sections == nil {
					named.Sections = map[string]AuditTitledPair{}
				}
				named.Sections[id] = AuditTitledPair{TitleAr: title.TitleAr, TitleEn: title.TitleEn}
			}
		}
		if named.Course != nil || named.Lesson != nil || named.Sections != nil || named.Institution != nil || named.Subject != nil {
			event.Context = &named
		}
	}
	return nil
}

// auditTitle is one resolved name; code is empty for everything but a Subject.
type auditTitle struct {
	TitleAr, TitleEn, Code string
}

func (title auditTitle) entity(id string) *AuditNamedEntity {
	return &AuditNamedEntity{ID: id, TitleAr: title.TitleAr, TitleEn: title.TitleEn, Code: title.Code}
}

// auditTitles runs one set read whose rows are (id, Arabic name, English name, code).
func auditTitles(ctx context.Context, tx pgx.Tx, ids map[string]bool, query string) (map[string]auditTitle, error) {
	titles := map[string]auditTitle{}
	if len(ids) == 0 {
		return titles, nil
	}
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	rows, err := tx.Query(ctx, query, list)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var title auditTitle
		if err := rows.Scan(&id, &title.TitleAr, &title.TitleEn, &title.Code); err != nil {
			return nil, err
		}
		titles[id] = title
	}
	return titles, rows.Err()
}
