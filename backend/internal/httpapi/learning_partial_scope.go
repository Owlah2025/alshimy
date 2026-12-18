package httpapi

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/gradex/backend/internal/entitlement"
	"github.com/Owlah2025/gradex/backend/internal/learning"
)

// Section access as the Course read presents it (D-119 item 4). A Course-wide
// Student owns every Section; a Section-scoped Student owns only the Sections
// holding a Lesson the evaluator lets them read.
const (
	sectionAccessOwned    = "owned"
	sectionAccessNotOwned = "not_owned"
	// sectionAccessKept is a Section the Student does not own that holds a
	// Lesson a published move preserved for them (D-119 item 9).
	sectionAccessKept = "kept"
)

// partialCourseScope is the evaluator's per-Lesson classification of one
// Course for a Student whose access is not Course-wide. Nothing here decides
// access: every value is read from EvaluateLessonReads, and a Lesson absent
// from its result is denied.
type partialCourseScope struct {
	// Decision summarizes the readable Lessons for the Course header: active
	// when any Lesson is active, otherwise expired; never Course-wide.
	Decision entitlement.ReadDecision
	// Lessons holds the decision of every readable (active or expired) Lesson.
	Lessons map[string]entitlement.ReadDecision
	// Readable is the live graph narrowed to readable Lessons and the Sections
	// that hold them, in authored order.
	Readable learning.CourseGraph
	// TotalSections is how many Sections the Course presents to this Student
	// (its live graph without the archived Lessons they may not see), owned or
	// not: the denominator of "2 of 4 sections".
	TotalSections int
}

// ownedSectionCount is how many Sections the Student owns: readable Sections
// that are not reached only through preserved Lessons.
func (s partialCourseScope) ownedSectionCount() int {
	owned := 0
	for _, section := range s.Readable.Sections {
		if !s.sectionKept(section) {
			owned++
		}
	}
	return owned
}

func (s partialCourseScope) lessonActive(lessonID string) bool {
	decision, ok := s.Lessons[lessonID]
	return ok && decision.State == entitlement.ReadActive
}

// lessonKept reports whether the Student reaches the Lesson only through
// preservation (D-119 item 9).
func (s partialCourseScope) lessonKept(lessonID string) bool {
	decision, ok := s.Lessons[lessonID]
	return ok && decision.Kept
}

// sectionKept reports whether every readable Lesson of the Section is kept:
// the Student owns none of it and reaches only preserved Lessons.
func (s partialCourseScope) sectionKept(section learning.CourseGraphSection) bool {
	if len(section.Lessons) == 0 {
		return false
	}
	for _, lesson := range section.Lessons {
		if !s.lessonKept(lesson.ID) {
			return false
		}
	}
	return true
}

func (s partialCourseScope) sectionOwned(sectionID string) bool {
	for _, section := range s.Readable.Sections {
		if section.ID == sectionID {
			return true
		}
	}
	return false
}

// readPartialCourseScope classifies every live Lesson of the Course in one
// bulk evaluator call. ok is false when the Student can read no Lesson.
func (h *learningHandlers) readPartialCourseScope(c *gin.Context, graph learning.CourseGraph) (partialCourseScope, bool, error) {
	decisions, err := h.evaluateCourseLessons(c, graph)
	if err != nil {
		return partialCourseScope{}, false, err
	}
	scope, ok := partialScopeFrom(hideArchivedLessons(graph, decisions), decisions)
	return scope, ok, nil
}

// evaluateCourseLessons is the one authority read a Course-level route makes:
// every live Lesson of the Course classified for this Student in one call.
func (h *learningHandlers) evaluateCourseLessons(c *gin.Context, graph learning.CourseGraph) (map[string]entitlement.ReadDecision, error) {
	return h.foundation.readEvaluator.EvaluateLessonReads(
		c.Request.Context(), c.GetString(ctxUserIDKey), graph.CourseID, graph.LessonIDs(), h.now().UTC(),
	)
}

// partialScopeFrom narrows the graph to the Lessons a Section-scoped Student
// can read. ok is false when they can read none.
func partialScopeFrom(graph learning.CourseGraph, decisions map[string]entitlement.ReadDecision) (partialCourseScope, bool) {
	scope := partialCourseScope{
		Lessons: make(map[string]entitlement.ReadDecision),
		Readable: learning.CourseGraph{
			CourseID: graph.CourseID, RevisionID: graph.RevisionID, RevisionNo: graph.RevisionNo,
			TitleAr: graph.TitleAr, TitleEn: graph.TitleEn,
		},
		TotalSections: len(graph.Sections),
	}
	var activeEnd, expiredEnd *time.Time
	anyActive, anyExpired := false, false
	for _, section := range graph.Sections {
		readable := learning.CourseGraphSection{
			ID: section.ID, TitleAr: section.TitleAr, TitleEn: section.TitleEn, Position: section.Position,
		}
		for _, lesson := range section.Lessons {
			decision, ok := decisions[lesson.ID]
			if !ok || decision.CourseWide {
				// A Course-wide decision never reaches this path; seeing one here means
				// the caller's first read and this one disagree, so fail closed.
				continue
			}
			switch decision.State {
			case entitlement.ReadActive:
				anyActive = true
				activeEnd = laterTime(activeEnd, decision.ExpiresAt)
			case entitlement.ReadExpired:
				anyExpired = true
				expiredEnd = laterTime(expiredEnd, decision.ExpiresAt)
			default:
				continue
			}
			scope.Lessons[lesson.ID] = decision
			readable.Lessons = append(readable.Lessons, lesson)
		}
		if len(readable.Lessons) > 0 {
			scope.Readable.Sections = append(scope.Readable.Sections, readable)
		}
	}
	switch {
	case anyActive:
		scope.Decision = entitlement.ReadDecision{State: entitlement.ReadActive, Reason: entitlement.ReasonAllowed, ExpiresAt: activeEnd}
	case anyExpired:
		scope.Decision = entitlement.ReadDecision{State: entitlement.ReadExpired, Reason: entitlement.ReasonExpired, ExpiresAt: expiredEnd}
	default:
		return partialCourseScope{}, false
	}
	return scope, true
}

// partialCourseProgress is the progress of a Section-scoped Student counted
// over the Lessons they can read, with the Lesson a "continue" link should
// open: the part-watched one, then the first unfinished one, then none. Only
// an active Lesson is ever offered.
type partialCourseProgress struct {
	Scope    partialCourseScope
	Summary  learning.CourseProgressSummary
	ByLesson map[string]learning.Progress
	Resume   *learning.CourseGraphLesson
}

func (h *learningHandlers) readPartialCourseProgress(c *gin.Context, courseID string) (partialCourseProgress, bool, error) {
	graph, err := h.foundation.readRepository.ReadCourseGraph(c.Request.Context(), courseID)
	if err != nil {
		return partialCourseProgress{}, false, err
	}
	scope, ok, err := h.readPartialCourseScope(c, graph)
	if err != nil || !ok {
		return partialCourseProgress{}, ok, err
	}
	enrollmentID, err := h.foundation.readRepository.EnrollmentID(c.Request.Context(), c.GetString(ctxUserIDKey), courseID)
	if err != nil {
		return partialCourseProgress{}, false, err
	}
	byLesson, summary, err := h.foundation.readRepository.ReadCourseProgress(c.Request.Context(), enrollmentID, courseID, scope.Readable)
	if err != nil {
		return partialCourseProgress{}, false, err
	}
	// A completion record is a fact about the whole Course; a Student who can
	// read only part of it is never presented one.
	summary.Completion = nil
	result := partialCourseProgress{Scope: scope, Summary: summary, ByLesson: byLesson}
	var firstUnfinished *learning.CourseGraphLesson
	for _, section := range scope.Readable.Sections {
		for index := range section.Lessons {
			lesson := section.Lessons[index]
			if !scope.lessonActive(lesson.ID) || !lesson.Released() {
				continue
			}
			progress := byLesson[lesson.ID]
			if progress.Completed {
				continue
			}
			if progress.LastPositionSeconds > 0 && result.Resume == nil {
				candidate := lesson
				result.Resume = &candidate
			}
			if firstUnfinished == nil {
				candidate := lesson
				firstUnfinished = &candidate
			}
		}
	}
	if result.Resume == nil {
		result.Resume = firstUnfinished
	}
	return result, true, nil
}

func laterTime(current, candidate *time.Time) *time.Time {
	if candidate == nil {
		return current
	}
	if current == nil || candidate.After(*current) {
		value := candidate.UTC()
		return &value
	}
	return current
}

// hideArchivedLessons narrows the live graph to what this Student may see
// (D-119 archive): an archived Lesson the evaluator denies them is not listed,
// counted or navigated to, and a Section left with nothing is dropped. Every
// other Lesson is kept exactly as before, whatever its decision.
func hideArchivedLessons(graph learning.CourseGraph, decisions map[string]entitlement.ReadDecision) learning.CourseGraph {
	visible := graph
	visible.Sections = make([]learning.CourseGraphSection, 0, len(graph.Sections))
	for _, section := range graph.Sections {
		kept := section
		kept.Lessons = make([]learning.CourseGraphLesson, 0, len(section.Lessons))
		for _, lesson := range section.Lessons {
			if lesson.Archived {
				if decision, ok := decisions[lesson.ID]; !ok || decision.State == entitlement.ReadDenied {
					continue
				}
			}
			kept.Lessons = append(kept.Lessons, lesson)
		}
		if len(kept.Lessons) > 0 {
			visible.Sections = append(visible.Sections, kept)
		}
	}
	return visible
}

// hasArchivedLesson reports whether the graph holds any archived Lesson, so a
// route that does not otherwise classify every Lesson knows it must.
func hasArchivedLesson(graph learning.CourseGraph) bool {
	for _, section := range graph.Sections {
		for _, lesson := range section.Lessons {
			if lesson.Archived {
				return true
			}
		}
	}
	return false
}
