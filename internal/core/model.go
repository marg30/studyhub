// Package core holds StudyHub's domain model and business rules.
// It knows nothing about HTTP, Discord or SQL.
package core

import (
	"errors"
	"time"
)

type Role string

const (
	RoleAdmin   Role = "admin"
	RoleMentor  Role = "mentor"
	RoleStudent Role = "student"
)

type ReviewStatus string

const (
	StatusPending      ReviewStatus = "pending"
	StatusApproved     ReviewStatus = "approved"
	StatusNeedsChanges ReviewStatus = "needs_changes"
)

// Errors that callers can match with errors.Is.
var (
	ErrInvalid   = errors.New("invalid input")
	ErrForbidden = errors.New("not allowed")
	ErrNotFound  = errors.New("not found")
	ErrConflict  = errors.New("conflict")
)

type User struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Role      Role      `json:"role"`
	DiscordID string    `json:"discord_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Course struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type Group struct {
	ID       int64  `json:"id"`
	CourseID int64  `json:"course_id"`
	Name     string `json:"name"`
	// Filled in when listing groups.
	CourseTitle string `json:"course_title,omitempty"`
}

type Assignment struct {
	ID        int64     `json:"id"`
	GroupID   int64     `json:"group_id"`
	Title     string    `json:"title"`
	DueAt     time.Time `json:"due_at"`
	CreatedBy int64     `json:"created_by"`
}

type Submission struct {
	ID           int64        `json:"id"`
	AssignmentID int64        `json:"assignment_id"`
	StudentID    int64        `json:"student_id"`
	Content      string       `json:"content"`
	Version      int          `json:"version"`
	SubmittedAt  time.Time    `json:"submitted_at"`
	Late         bool         `json:"late"`
	Status       ReviewStatus `json:"status"`
	Feedback     string       `json:"feedback,omitempty"`
	ReviewedBy   int64        `json:"reviewed_by,omitempty"`
	// Filled in for the review queue only.
	StudentName     string `json:"student_name,omitempty"`
	AssignmentTitle string `json:"assignment_title,omitempty"`
}

type Session struct {
	ID      int64     `json:"id"`
	GroupID int64     `json:"group_id"`
	Title   string    `json:"title"`
	HeldAt  time.Time `json:"held_at"`
}

type Progress struct {
	StudentID        int64 `json:"student_id"`
	Assignments      int   `json:"assignments"`
	Submitted        int   `json:"submitted"`
	Approved         int   `json:"approved"`
	Late             int   `json:"late"`
	Sessions         int   `json:"sessions"`
	SessionsAttended int   `json:"sessions_attended"`
}

type GroupStats struct {
	GroupID  int64  `json:"group_id"`
	Name     string `json:"name"`
	Students int    `json:"students"`
	// Participation is submissions received / submissions expected (0 to 1).
	Participation float64 `json:"participation"`
}

type AssignmentStats struct {
	AssignmentID int64  `json:"assignment_id"`
	Title        string `json:"title"`
	Expected     int    `json:"expected"`
	Submitted    int    `json:"submitted"`
}

type Report struct {
	Assignments      []AssignmentStats `json:"assignments"`
	Groups           []GroupStats      `json:"groups"`
	InactiveStudents []User            `json:"inactive_students"`
	ReviewsByMentor  []MentorStats     `json:"reviews_by_mentor"`
}

type MentorStats struct {
	MentorID int64  `json:"mentor_id"`
	Name     string `json:"name"`
	Reviews  int    `json:"reviews"`
}

type StudentAssignment struct {
	Assignment Assignment  `json:"assignment"`
	Submission *Submission `json:"submission"`
}
