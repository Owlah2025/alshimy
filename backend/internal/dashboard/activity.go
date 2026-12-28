package dashboard

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

const activitiesShown = 10

// Activity is one thing that happened. It never holds a name of an asker or a word
// of a question, because the board stays open on screens.
type Activity struct {
	At time.Time `json:"at"`
	// Kind chooses the sentence.
	Kind string `json:"kind"`
	// By is the admin, and null for what the site did itself.
	By *string `json:"by"`
	// Text is the title of a lesson or a series.
	Text *string `json:"text"`
	// Link is the page of the panel, while there is one.
	Link *string `json:"link"`
}

// sentence is the kind of an entry of the audit log on the board: for what an admin
// did, and for what the site did itself. An empty one is left out.
type sentence struct{ admin, site string }

func admins(kind string) sentence { return sentence{admin: kind} }

// sentences are the kinds of the audit log that the board shows. The others stand in
// the test, each with its reason.
var sentences = map[string]sentence{
	"QUESTION_ANSWERED":       admins("question_answered"),
	"QUESTION_ANSWER_CHANGED": admins("answer_changed"),
	"QUESTION_PUBLISHED":      admins("question_published"),
	"QUESTION_UNPUBLISHED":    admins("question_unpublished"),
	"QUESTION_CLOSED":         admins("question_closed"),
	"QUESTION_DELETED":        admins("question_deleted"),

	"LESSON_CREATED":     {admin: "created", site: "lesson_from_youtube"},
	"ITEM_CREATED":       admins("created"),
	"SERIES_CREATED":     admins("created"),
	"SERIES_IMPORTED":    admins("imported"),
	"LESSON_PUBLISHED":   admins("published"),
	"ITEM_PUBLISHED":     admins("published"),
	"SERIES_PUBLISHED":   admins("published"),
	"LESSON_HIDDEN":      {admin: "hidden", site: "gone_from_youtube"},
	"ITEM_HIDDEN":        {admin: "hidden", site: "gone_from_youtube"},
	"SERIES_HIDDEN":      admins("hidden"),
	"LESSON_UNPUBLISHED": admins("unpublished"),
	"ITEM_UNPUBLISHED":   admins("unpublished"),
	"SERIES_UNPUBLISHED": admins("unpublished"),
	// The site changes lessons itself when their titles change on YouTube.
	"LESSON_UPDATED":  admins("updated"),
	"ITEM_UPDATED":    admins("updated"),
	"SERIES_UPDATED":  admins("updated"),
	"LESSON_DELETED":  admins("deleted"),
	"ITEM_DELETED":    admins("deleted"),
	"SERIES_DELETED":  admins("deleted"),
	"LESSON_RESTORED": admins("restored"),
	"ITEM_RESTORED":   admins("restored"),
	"SERIES_RESTORED": admins("restored"),
	"VIDEO_READY":     {admin: "video_ready", site: "video_ready"},
	"VIDEO_REMOVED":   admins("video_removed"),

	"LIVE_STARTED":           admins("live_started"),
	"LIVE_STOPPED":           admins("live_stopped"),
	"PROMO_CREATED":          admins("promos"),
	"PROMO_UPDATED":          admins("promos"),
	"PROMO_DELETED":          admins("promos"),
	"SCHEDULE_ENTRY_CREATED": admins("schedule"),
	"SCHEDULE_ENTRY_UPDATED": admins("schedule"),
	"SCHEDULE_ENTRY_DELETED": admins("schedule"),
	"CATEGORY_CREATED":       admins("terms"),
	"CATEGORY_UPDATED":       admins("terms"),
	"CATEGORY_DELETED":       admins("terms"),
	"ITEM_TYPE_CREATED":      admins("terms"),
	"ITEM_TYPE_UPDATED":      admins("terms"),
	"ITEM_TYPE_DELETED":      admins("terms"),
	"SETTINGS_UPDATED":       admins("settings"),
	"ADMIN_ADDED":            admins("admin_added"),
	"ADMIN_REMOVED":          admins("admin_removed"),

	// Nobody learns here which student it is: the board stays open on screens.
	"EXAM_PUBLISHED":     admins("exam_published"),
	"EXAM_CLOSED":        admins("exam_closed"),
	"EXAM_DELETED":       admins("exam_deleted"),
	"ATTEMPT_RELEASED":   admins("result_released"),
	"ATTEMPT_REOPENED":   admins("result_reopened"),
	"ATTEMPT_DELETED":    admins("attempt_deleted"),
	"STUDENT_RENAMED":    admins("student_renamed"),
	"STUDENT_SUSPENDED":  admins("student_suspended"),
	"STUDENT_REINSTATED": admins("student_reinstated"),
	"STUDENT_DELETED":    admins("student_deleted"),
}

// What does not come from the audit log.
const (
	questionReceived = "question_received"
	filmFailed       = "film_failed"
)

// lastActivities are the newest of the audit log, the questions and the films that
// could not be prepared.
func (s *Service) lastActivities(ctx context.Context) ([]Activity, error) {
	byAdmins, bySite := kindsSaid()
	logged, err := s.activities(ctx, `
		SELECT e.occurred_at, e.action, e.actor_role = 'SYSTEM', a.display_name,
		       COALESCE(i.title, s.title, x.title, CASE WHEN e.target_type IN ('LESSON', 'ITEM', 'SERIES') THEN e.metadata->>'title' END),
		       CASE WHEN q.id IS NOT NULL THEN '/admin/questions/' || q.id
		            WHEN i.id IS NOT NULL THEN '/admin/items/' || i.id
		            WHEN s.id IS NOT NULL THEN '/admin/series/' || s.id
		            WHEN x.id IS NOT NULL THEN '/admin/exams/' || x.id
		            WHEN t.id IS NOT NULL THEN '/admin/grading/' || t.id
		            WHEN p.id IS NOT NULL THEN '/admin/students/' || p.id END
		  FROM (SELECT * FROM audit_events
		         WHERE CASE WHEN actor_role = 'SYSTEM' THEN action = ANY($2) ELSE action = ANY($1) END
		           -- The import of a series says it for its lessons.
		           AND NOT (action = 'LESSON_CREATED' AND actor_role <> 'SYSTEM' AND metadata ? 'youtube_video_id')
		         ORDER BY occurred_at DESC, id LIMIT $3) e
		  LEFT JOIN accounts a ON a.id = e.actor_account_id
		  LEFT JOIN questions q ON q.id = CASE WHEN e.target_type = 'QUESTION' THEN e.target_id::uuid END
		  LEFT JOIN items i ON i.id = CASE WHEN e.target_type IN ('LESSON', 'ITEM') THEN e.target_id::uuid END AND i.deleted_at IS NULL
		  LEFT JOIN series s ON s.id = CASE WHEN e.target_type = 'SERIES' THEN e.target_id::uuid END AND s.deleted_at IS NULL
		  LEFT JOIN exams m ON m.id = CASE WHEN e.target_type = 'EXAM' THEN e.target_id::uuid END
		  LEFT JOIN series x ON x.id = m.series_id AND x.deleted_at IS NULL
		  LEFT JOIN exam_attempts t ON t.id = CASE WHEN e.target_type = 'EXAM_ATTEMPT' THEN e.target_id::uuid END
		  LEFT JOIN accounts p ON p.id = CASE WHEN e.module = 'STUDENTS' THEN e.target_id::uuid END AND p.role = 'STUDENT' AND p.status <> 'DELETED'`,
		byAdmins, bySite, activitiesShown)
	if err != nil {
		return nil, err
	}
	received, err := s.activities(ctx, `
		SELECT created_at, '`+questionReceived+`', true, NULL, NULL, '/admin/questions/' || id
		  FROM questions ORDER BY created_at DESC, id LIMIT $1`, activitiesShown)
	if err != nil {
		return nil, err
	}
	failed, err := s.activities(ctx, `
		SELECT max(p.completed_at), '`+filmFailed+`', true, NULL, i.title, '/admin/items/' || i.id
		  FROM processing_attempts p
		  JOIN items i ON p.asset_version_id IN (i.pending_video_asset_id, i.video_asset_id)
		 WHERE p.state = 'FAILED' AND p.attempt_kind = 'FULL' AND i.deleted_at IS NULL
		 GROUP BY i.id, i.title ORDER BY 1 DESC, i.id LIMIT $1`, activitiesShown)
	if err != nil {
		return nil, err
	}
	all := append(append(logged, received...), failed...)
	slices.SortStableFunc(all, func(a, b Activity) int { return cmp.Compare(b.At.UnixNano(), a.At.UnixNano()) })
	return all[:min(len(all), activitiesShown)], nil
}

// kindsSaid are the kinds that have a sentence when an admin did it, and when the
// site did.
func kindsSaid() (byAdmins, bySite []string) {
	for kind, says := range sentences {
		if says.admin != "" {
			byAdmins = append(byAdmins, kind)
		}
		if says.site != "" {
			bySite = append(bySite, kind)
		}
	}
	return byAdmins, bySite
}

func (s *Service) activities(ctx context.Context, sql string, args ...any) ([]Activity, error) {
	rows, err := s.from.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("reading what happened: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Activity, error) {
		var activity Activity
		var bySite bool
		err := row.Scan(&activity.At, &activity.Kind, &bySite, &activity.By, &activity.Text, &activity.Link)
		if says, logged := sentences[activity.Kind]; logged {
			activity.Kind = says.admin
			if bySite {
				activity.Kind = says.site
			}
		}
		return activity, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading what happened: %w", err)
	}
	return found, nil
}
