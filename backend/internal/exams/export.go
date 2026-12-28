package exams

import (
	"bufio"
	"context"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/admin"
	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// resultColumns are the first line of the file. Beside the panel it is the only
// place with the address of a student (Q8), and it has no answer.
var resultColumns = []string{"الاسم", "الإيميل", "المحاولة", "بدأ", "سلّم", "الدرجة", "من", "النسبة %", "النتيجة", "الحالة", "اعتمد النتيجة"}

// WriteResults writes every submitted attempt of an exam as a file that a program
// for spreadsheets opens (FR-042, research R15). The rows go out while they are
// read. begin is called when nothing can be refused any more; an error after it
// means that the file is not whole.
func (s *Service) WriteResults(ctx context.Context, actor content.Actor, exam string, begin func() io.Writer) error {
	if err := s.examIsThere(ctx, exam); err != nil {
		return err
	}
	if err := s.endThose(ctx, `exam_id = $1::uuid`, exam); err != nil {
		return err
	}
	if err := s.write(ctx, func(tx pgx.Tx) error {
		return s.record(ctx, tx, actor, admin.AuditEvent{Action: "EXAM_RESULTS_DOWNLOADED", TargetType: "EXAM", TargetID: exam})
	}); err != nil {
		return err
	}
	rows, err := s.db.Query(ctx, `
		SELECT u.display_name, u.email,
		       (SELECT count(*) FROM exam_attempts o WHERE o.exam_id = a.exam_id AND o.account_id = a.account_id AND (o.started_at, o.id) <= (a.started_at, a.id)),
		       a.started_at, a.submitted_at, a.auto_points + a.essay_points, v.points, a.passed, g.display_name
		  FROM exam_attempts a JOIN exam_versions v ON v.id = a.version_id JOIN accounts u ON u.id = a.account_id LEFT JOIN accounts g ON g.id = a.graded_by
		 WHERE a.exam_id = $1::uuid AND a.status <> 'in_progress' ORDER BY a.submitted_at, a.id`, exam)
	if err != nil {
		return failed("reading the results", err)
	}
	defer rows.Close()
	file := bufio.NewWriterSize(begin(), 32<<10)
	// Without this mark Excel shows Arabic letters as signs.
	file.WriteString("\ufeff")
	writeLine(file, resultColumns)
	for rows.Next() {
		var name, email string
		var number, total int
		var started, submitted time.Time
		var points *int
		var passed *bool
		var by *string
		if err := rows.Scan(&name, &email, &number, &started, &submitted, &points, &total, &passed, &by); err != nil {
			return failed("reading the results", err)
		}
		line := []string{name, email, strconv.Itoa(number), s.inCairo(started), s.inCairo(submitted), "", strconv.Itoa(total), "", "", "مستنية التصحيح", ""}
		if points != nil && passed != nil {
			line[5], line[7], line[8], line[9] = strconv.Itoa(*points), strconv.Itoa(Percent(*points, total)), "لم ينجح", "معتمدة"
			if *passed {
				line[8] = "ناجح"
			}
		}
		if by != nil {
			line[10] = *by
		}
		if err := writeLine(file, line); err != nil {
			return failed("writing the results", err)
		}
	}
	if err := rows.Err(); err != nil {
		return failed("reading the results", err)
	}
	if err := file.Flush(); err != nil {
		return failed("writing the results", err)
	}
	return nil
}

func (s *Service) inCairo(at time.Time) string { return at.In(s.cairo).Format("2006-01-02 15:04") }

// writeLine writes one line of the file, with every cell in quotes. A cell that a
// program would run as a formula gets an apostrophe in front.
func writeLine(file *bufio.Writer, cells []string) error {
	for i, cell := range cells {
		if i > 0 {
			file.WriteByte(',')
		}
		file.WriteByte('"')
		if cell != "" && strings.IndexByte("=+-@\t\r\n", cell[0]) >= 0 {
			file.WriteByte('\'')
		}
		file.WriteString(strings.ReplaceAll(cell, `"`, `""`))
		file.WriteByte('"')
	}
	_, err := file.WriteString("\r\n")
	return err
}
