// Package exams is the exam of a series: its questions, its published versions,
// the attempts of the students and their results (spec 007, US5 to US10). It
// knows an account only by its id.
package exams

import "time"

// Limits of an exam and its questions (data-model.md, BR-E4, BR-E5).
const (
	MaxQuestions = 100

	minQuestionText = 3
	maxQuestionText = 1000
	minOptions      = 2
	maxOptions      = 6
	maxOptionText   = 300
	maxExplanation  = 1000
	maxNotes        = 3000

	MinEssayPoints = 1
	MaxEssayPoints = 100
	minEssayLength = 100
	maxEssayLength = 5000

	minDuration = 1
	maxDuration = 180
	minAttempts = 1
	maxAttempts = 20
	// DefaultPassPct is what an exam begins with (BR-E4).
	DefaultPassPct = 60
)

// Grace is how long after the end of an attempt answers are taken that were on
// their way (BR-E6).
const Grace = 30 * time.Second

// Passes says whether so many points reach the pass mark. Whole numbers on both
// sides: nothing is rounded (research R12).
func Passes(points, total, passPct int) bool { return 100*points >= passPct*total }

// PointsToPass is the smallest number of points that passes.
func PointsToPass(passPct, total int) int { return (passPct*total + 99) / 100 }

// Percent is cut down and never rounded up: 59.9% is not a 60% that failed (D15).
func Percent(points, total int) int { return 100 * points / total }
