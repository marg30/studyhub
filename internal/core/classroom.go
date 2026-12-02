package core

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *Service) CreateCourse(actor User, title string) (c Course, err error) {
	if err := adminOnly(actor); err != nil {
		return c, err
	}
	if title, err = required("title", title); err != nil {
		return c, err
	}
	err = s.db.QueryRow(`INSERT INTO courses (title) VALUES ($1) RETURNING id, title`, title).Scan(&c.ID, &c.Title)
	return c, dbErr(err)
}

func (s *Service) Courses(actor User) ([]Course, error) {
	if err := adminOnly(actor); err != nil {
		return nil, err
	}
	return list(s.db, func(r *sql.Rows, c *Course) error { return r.Scan(&c.ID, &c.Title) },
		`SELECT id, title FROM courses ORDER BY id`)
}

func (s *Service) CreateGroup(actor User, courseID int64, name string) (g Group, err error) {
	if err := adminOnly(actor); err != nil {
		return g, err
	}
	if name, err = required("name", name); err != nil {
		return g, err
	}
	err = s.db.QueryRow(`INSERT INTO groups (course_id, name) VALUES ($1, $2) RETURNING id, course_id, name`,
		courseID, name).Scan(&g.ID, &g.CourseID, &g.Name)
	return g, dbErr(err)
}

// Groups lists every group for admins, and only their own for everyone else.
func (s *Service) Groups(actor User) ([]Group, error) {
	return list(s.db, func(r *sql.Rows, g *Group) error {
		return r.Scan(&g.ID, &g.CourseID, &g.Name, &g.CourseTitle)
	}, `SELECT g.id, g.course_id, g.name, c.title FROM groups g JOIN courses c ON c.id = g.course_id
		WHERE $1 OR EXISTS (SELECT 1 FROM group_members m WHERE m.group_id = g.id AND m.user_id = $2)
		ORDER BY g.id`, actor.Role == RoleAdmin, actor.ID)
}

// AddMember puts a mentor or student in a group. Adding twice is harmless.
func (s *Service) AddMember(actor User, groupID, userID int64) error {
	if err := adminOnly(actor); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO group_members (group_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		groupID, userID)
	return dbErr(err)
}

// Members lists the students of a group, for its staff.
func (s *Service) Members(actor User, groupID int64) ([]User, error) {
	if err := s.staffOf(actor, groupID); err != nil {
		return nil, err
	}
	return list(s.db, func(r *sql.Rows, u *User) error { return scanUser(r, u) },
		`SELECT `+userColumns+` FROM users JOIN group_members m ON m.user_id = users.id
		WHERE m.group_id = $1 AND role = 'student' ORDER BY name, id`, groupID)
}

func (s *Service) CreateAssignment(actor User, groupID int64, title string, due time.Time) (a Assignment, err error) {
	if title, err = required("title", title); err != nil {
		return a, err
	}
	if err := s.staffOf(actor, groupID); err != nil {
		return a, err
	}
	if !due.After(s.now()) {
		return a, fmt.Errorf("%w: due_at must be in the future", ErrInvalid)
	}
	err = scanAssignment(s.db.QueryRow(`INSERT INTO assignments (group_id, title, due_at, created_by)
		VALUES ($1, $2, $3, $4) RETURNING `+assignmentColumns, groupID, title, due, actor.ID), &a)
	return a, dbErr(err)
}

const assignmentColumns = `id, group_id, title, due_at, created_by`

func scanAssignment(r scanner, a *Assignment) error {
	return r.Scan(&a.ID, &a.GroupID, &a.Title, &a.DueAt, &a.CreatedBy)
}

const submissionColumns = `s.id, s.assignment_id, s.student_id, s.content, s.version, s.submitted_at,
	s.late, s.status, s.feedback, COALESCE(s.reviewed_by, 0)`

func submissionFields(x *Submission) []any {
	return []any{&x.ID, &x.AssignmentID, &x.StudentID, &x.Content, &x.Version, &x.SubmittedAt,
		&x.Late, &x.Status, &x.Feedback, &x.ReviewedBy}
}

// Submit creates or replaces a student's answer. One submission exists per
// student per assignment. It can be replaced until it is approved. Late
// answers are accepted and flagged.
func (s *Service) Submit(actor User, assignmentID int64, content string) (sub Submission, err error) {
	if content, err = required("content", content); err != nil {
		return sub, err
	}
	var a Assignment
	err = scanAssignment(s.db.QueryRow(`SELECT `+assignmentColumns+` FROM assignments WHERE id = $1`, assignmentID), &a)
	if err != nil {
		return sub, dbErr(err)
	}
	member, err := s.isMember(a.GroupID, actor.ID)
	if err != nil {
		return sub, err
	}
	if actor.Role != RoleStudent || !member {
		return sub, fmt.Errorf("%w: only students of the group can submit", ErrForbidden)
	}
	now := s.now()
	// One statement, so simultaneous submissions cannot create duplicates.
	err = s.db.QueryRow(`INSERT INTO submissions AS s (assignment_id, student_id, content, submitted_at, late)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (assignment_id, student_id) DO UPDATE SET
			content = EXCLUDED.content, submitted_at = EXCLUDED.submitted_at, late = EXCLUDED.late,
			version = s.version + 1, status = 'pending', feedback = '', reviewed_by = NULL
		WHERE s.status <> 'approved'
		RETURNING `+submissionColumns,
		a.ID, actor.ID, content, now, now.After(a.DueAt)).Scan(submissionFields(&sub)...)
	if errors.Is(err, sql.ErrNoRows) {
		return sub, fmt.Errorf("%w: submission already approved", ErrConflict)
	}
	return sub, dbErr(err)
}

// Review records a mentor's decision. The mentor names the version they read,
// so a student's resubmission cannot be approved unseen, and two mentors
// cannot both review the same version.
func (s *Service) Review(actor User, submissionID int64, version int, status ReviewStatus, feedback string) (sub Submission, err error) {
	if status != StatusApproved && status != StatusNeedsChanges {
		return sub, fmt.Errorf("%w: status must be approved or needs_changes", ErrInvalid)
	}
	if len(feedback) > maxContent {
		return sub, fmt.Errorf("%w: feedback too long", ErrInvalid)
	}
	var groupID int64
	err = s.db.QueryRow(`SELECT a.group_id FROM submissions s JOIN assignments a ON a.id = s.assignment_id
		WHERE s.id = $1`, submissionID).Scan(&groupID)
	if err != nil {
		return sub, dbErr(err)
	}
	if err := s.staffOf(actor, groupID); err != nil {
		return sub, err
	}
	err = s.tx(func(tx *sql.Tx) error {
		// PostgreSQL rechecks the WHERE clause after waiting for a row lock,
		// so only one of several simultaneous reviews matches.
		err := tx.QueryRow(`UPDATE submissions AS s SET status = $1, feedback = $2, reviewed_by = $3
			WHERE s.id = $4 AND s.version = $5 AND s.status = 'pending'
			RETURNING `+submissionColumns,
			string(status), feedback, actor.ID, submissionID, version).Scan(submissionFields(&sub)...)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: already reviewed or resubmitted, reload the queue", ErrConflict)
		}
		if err != nil {
			return dbErr(err)
		}
		_, err = tx.Exec(`INSERT INTO reviews (submission_id, version, mentor_id, reviewed_at) VALUES ($1, $2, $3, $4)`,
			submissionID, version, actor.ID, s.now())
		return dbErr(err)
	})
	if err != nil {
		return Submission{}, err
	}
	return sub, nil
}

// PendingSubmissions is the mentor's review queue for a group, oldest first.
func (s *Service) PendingSubmissions(actor User, groupID int64) ([]Submission, error) {
	if err := s.staffOf(actor, groupID); err != nil {
		return nil, err
	}
	return list(s.db, func(r *sql.Rows, x *Submission) error {
		return r.Scan(append(submissionFields(x), &x.StudentName, &x.AssignmentTitle)...)
	}, `SELECT `+submissionColumns+`, u.name, a.title FROM submissions s
		JOIN assignments a ON a.id = s.assignment_id JOIN users u ON u.id = s.student_id
		WHERE a.group_id = $1 AND s.status = 'pending' ORDER BY s.submitted_at, s.id`, groupID)
}

const sessionColumns = `id, group_id, title, held_at`

func scanSession(r scanner, x *Session) error {
	return r.Scan(&x.ID, &x.GroupID, &x.Title, &x.HeldAt)
}

func (s *Service) CreateSession(actor User, groupID int64, title string, heldAt time.Time) (x Session, err error) {
	if title, err = required("title", title); err != nil {
		return x, err
	}
	if heldAt.IsZero() {
		return x, fmt.Errorf("%w: held_at is required", ErrInvalid)
	}
	if err := s.staffOf(actor, groupID); err != nil {
		return x, err
	}
	err = scanSession(s.db.QueryRow(`INSERT INTO study_sessions (group_id, title, held_at)
		VALUES ($1, $2, $3) RETURNING `+sessionColumns, groupID, title, heldAt), &x)
	return x, dbErr(err)
}

func (s *Service) Sessions(actor User, groupID int64) ([]Session, error) {
	if err := s.staffOf(actor, groupID); err != nil {
		return nil, err
	}
	return list(s.db, func(r *sql.Rows, x *Session) error { return scanSession(r, x) },
		`SELECT `+sessionColumns+` FROM study_sessions WHERE group_id = $1 ORDER BY held_at DESC, id`, groupID)
}

func (s *Service) session(actor User, sessionID int64) (x Session, err error) {
	err = scanSession(s.db.QueryRow(`SELECT `+sessionColumns+` FROM study_sessions WHERE id = $1`, sessionID), &x)
	if err != nil {
		return x, dbErr(err)
	}
	return x, s.staffOf(actor, x.GroupID)
}

// Attendance lists the IDs of the students present at a session.
func (s *Service) Attendance(actor User, sessionID int64) ([]int64, error) {
	if _, err := s.session(actor, sessionID); err != nil {
		return nil, err
	}
	return list(s.db, func(r *sql.Rows, id *int64) error { return r.Scan(id) },
		`SELECT student_id FROM attendance WHERE session_id = $1 ORDER BY student_id`, sessionID)
}

func (s *Service) MarkAttendance(actor User, sessionID, studentID int64) error {
	x, err := s.session(actor, sessionID)
	if err != nil {
		return err
	}
	if x.HeldAt.After(s.now()) {
		return fmt.Errorf("%w: session has not started", ErrInvalid)
	}
	var student bool
	err = s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM users u JOIN group_members m ON m.user_id = u.id
		WHERE u.id = $1 AND u.role = 'student' AND m.group_id = $2)`, studentID, x.GroupID).Scan(&student)
	if err != nil {
		return err
	}
	if !student {
		return fmt.Errorf("%w: not a student of this group", ErrInvalid)
	}
	_, err = s.db.Exec(`INSERT INTO attendance (session_id, student_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		sessionID, studentID)
	return dbErr(err)
}
