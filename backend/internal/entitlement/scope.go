package entitlement

// Covers evaluates an already-authoritative Course graph node. A Course grant
// reaches every Section in that Course; a Section grant reaches the exact
// stable Section identity the Lesson is live in, plus a Lesson a published
// same-Course move preserved for that very grant (D-119 item 9). No grant can
// cross Courses.
func Covers(record Record, lesson Lesson) bool {
	if coversByScope(record, lesson) {
		return true
	}
	return record.CourseID != "" && record.CourseID == lesson.CourseID &&
		record.ScopeKind == ScopeSection && preserves(lesson, record.ID)
}

// coversByScope is the grant's own scope, without preservation.
func coversByScope(record Record, lesson Lesson) bool {
	if record.CourseID == "" || lesson.CourseID == "" || record.CourseID != lesson.CourseID {
		return false
	}
	switch record.ScopeKind {
	case ScopeCourse:
		return record.ScopeID == lesson.CourseID
	case ScopeSection:
		return record.ScopeID != "" && record.ScopeID == lesson.SectionID
	default:
		return false
	}
}

func preserves(lesson Lesson, entitlementID string) bool {
	if entitlementID == "" {
		return false
	}
	for _, id := range lesson.PreservedFor {
		if id == entitlementID {
			return true
		}
	}
	return false
}
