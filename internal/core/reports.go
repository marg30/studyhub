package core

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Progress is visible to the student, to admins and to mentors who share a
// group with the student. Mentors only see the groups they share.
func (s *Service) Progress(actor User, studentID int64) (Progress, error) {
	p := Progress{StudentID: studentID}
	var role Role
	err := s.db.QueryRow(`SELECT role FROM users WHERE id = $1`, studentID).Scan(&role)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if role != RoleStudent {
		// Do not tell non-admins which IDs exist.
		if actor.Role != RoleAdmin {
			return p, ErrForbidden
		}
		return p, fmt.Errorf("%w: student %d", ErrNotFound, studentID)
	}
	all := actor.Role == RoleAdmin || actor.ID == studentID
	if !all {
		var shared bool
		err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM group_members a JOIN group_members b USING (group_id)
			WHERE a.user_id = $1 AND b.user_id = $2)`, studentID, actor.ID).Scan(&shared)
		if err != nil {
			return p, err
		}
		if actor.Role != RoleMentor || !shared {
			return p, ErrForbidden
		}
	}
	err = s.db.QueryRow(`
		WITH visible AS (
			SELECT group_id FROM group_members WHERE user_id = $1
			AND ($2 OR group_id IN (SELECT group_id FROM group_members WHERE user_id = $3))
		), work AS (
			SELECT s.id, s.status, s.late FROM assignments a
			LEFT JOIN submissions s ON s.assignment_id = a.id AND s.student_id = $1
			WHERE a.group_id IN (SELECT group_id FROM visible)
		), classes AS (
			SELECT t.student_id FROM study_sessions x
			LEFT JOIN attendance t ON t.session_id = x.id AND t.student_id = $1
			WHERE x.group_id IN (SELECT group_id FROM visible) AND x.held_at <= $4
		)
		SELECT (SELECT count(*) FROM work), (SELECT count(id) FROM work),
			(SELECT count(*) FROM work WHERE status = 'approved'), (SELECT count(*) FROM work WHERE late),
			(SELECT count(*) FROM classes), (SELECT count(student_id) FROM classes)`,
		studentID, all, actor.ID, s.now()).
		Scan(&p.Assignments, &p.Submitted, &p.Approved, &p.Late, &p.Sessions, &p.SessionsAttended)
	return p, err
}

// Report answers the admin questions. A student is inactive when they have not
// submitted or attended anything within the window, and joined before it.
func (s *Service) Report(actor User, window time.Duration) (r Report, err error) {
	if err := adminOnly(actor); err != nil {
		return r, err
	}
	r.Assignments, err = list(s.db, func(rows *sql.Rows, a *AssignmentStats) error {
		return rows.Scan(&a.AssignmentID, &a.Title, &a.Expected, &a.Submitted)
	}, `SELECT a.id, a.title, count(u.id), count(s.id)
		FROM assignments a
		LEFT JOIN (group_members m JOIN users u ON u.id = m.user_id AND u.role = 'student') ON m.group_id = a.group_id
		LEFT JOIN submissions s ON s.assignment_id = a.id AND s.student_id = u.id
		GROUP BY a.id ORDER BY a.id`)
	if err != nil {
		return r, err
	}
	r.Groups, err = list(s.db, func(rows *sql.Rows, g *GroupStats) error {
		return rows.Scan(&g.GroupID, &g.Name, &g.Students, &g.Participation)
	}, `WITH students AS (
			SELECT m.group_id, m.user_id FROM group_members m JOIN users u ON u.id = m.user_id WHERE u.role = 'student'
		), work AS (
			SELECT a.group_id, count(*) AS expected, count(s.id) AS received
			FROM assignments a JOIN students st ON st.group_id = a.group_id
			LEFT JOIN submissions s ON s.assignment_id = a.id AND s.student_id = st.user_id
			GROUP BY a.group_id
		)
		SELECT g.id, g.name, (SELECT count(*) FROM students st WHERE st.group_id = g.id),
			COALESCE(w.received::float8 / w.expected, 0) AS participation
		FROM groups g LEFT JOIN work w ON w.group_id = g.id
		ORDER BY participation DESC, g.id`)
	if err != nil {
		return r, err
	}
	// submissions.submitted_at holds the latest version only, which is the
	// one that matters for "recently".
	r.InactiveStudents, err = list(s.db, func(rows *sql.Rows, u *User) error { return scanUser(rows, u) },
		`SELECT `+userColumns+` FROM users u
		WHERE role = 'student' AND created_at < $1
		AND NOT EXISTS (SELECT 1 FROM submissions s WHERE s.student_id = u.id AND s.submitted_at >= $1)
		AND NOT EXISTS (SELECT 1 FROM attendance t JOIN study_sessions x ON x.id = t.session_id
			WHERE t.student_id = u.id AND x.held_at >= $1)
		ORDER BY id`, s.now().Add(-window))
	if err != nil {
		return r, err
	}
	r.ReviewsByMentor, err = list(s.db, func(rows *sql.Rows, m *MentorStats) error {
		return rows.Scan(&m.MentorID, &m.Name, &m.Reviews)
	}, `SELECT u.id, u.name, count(*) FROM reviews r JOIN users u ON u.id = r.mentor_id
		GROUP BY u.id ORDER BY count(*) DESC, u.id`)
	return r, err
}

// MyAssignments lists a student's assignments with their answer and feedback.
func (s *Service) MyAssignments(actor User) ([]StudentAssignment, error) {
	if actor.Role != RoleStudent {
		return []StudentAssignment{}, nil
	}
	return list(s.db, func(rows *sql.Rows, x *StudentAssignment) error {
		a := &x.Assignment
		var id, version, reviewer sql.NullInt64
		var content, status, feedback sql.NullString
		var at sql.NullTime
		var late sql.NullBool
		err := rows.Scan(&a.ID, &a.GroupID, &a.Title, &a.DueAt, &a.CreatedBy,
			&id, &content, &version, &at, &late, &status, &feedback, &reviewer)
		if err != nil || !id.Valid {
			return err
		}
		x.Submission = &Submission{
			ID: id.Int64, AssignmentID: a.ID, StudentID: actor.ID, Content: content.String,
			Version: int(version.Int64), SubmittedAt: at.Time, Late: late.Bool,
			Status: ReviewStatus(status.String), Feedback: feedback.String, ReviewedBy: reviewer.Int64,
		}
		return nil
	}, `SELECT a.id, a.group_id, a.title, a.due_at, a.created_by,
			s.id, s.content, s.version, s.submitted_at, s.late, s.status, s.feedback, s.reviewed_by
		FROM assignments a
		JOIN group_members m ON m.group_id = a.group_id AND m.user_id = $1
		LEFT JOIN submissions s ON s.assignment_id = a.id AND s.student_id = $1
		ORDER BY a.due_at, a.id`, actor.ID)
}

// ClaimReminders marks and returns assignments due within the window. The
// single UPDATE means two server instances never claim the same one. A crash
// between claiming and sending loses that reminder.
func (s *Service) ClaimReminders(window time.Duration) ([]Assignment, error) {
	now := s.now()
	return list(s.db, func(r *sql.Rows, a *Assignment) error { return scanAssignment(r, a) },
		`UPDATE assignments SET reminded_at = $1
		WHERE reminded_at IS NULL AND due_at > $1 AND due_at <= $2
		RETURNING `+assignmentColumns, now, now.Add(window))
}

// ReleaseReminder makes a failed reminder eligible again.
func (s *Service) ReleaseReminder(assignmentID int64) error {
	_, err := s.db.Exec(`UPDATE assignments SET reminded_at = NULL WHERE id = $1`, assignmentID)
	return err
}
