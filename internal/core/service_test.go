package core

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"studyhub/internal/testdb"
)

type fixture struct {
	s                             *Service
	now                           time.Time
	admin, mentor, student, other User
	group                         Group
	hw                            Assignment
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	var err error
	f.s, err = Open(testdb.DSN(t), func() time.Time { return f.now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.s.Close() })
	const token = "test-admin-token-0123456789"
	if err := f.s.Bootstrap(token); err != nil {
		t.Fatal(err)
	}
	f.admin, _, _ = f.s.Authenticate(token)
	user := func(name string, r Role) User {
		u, _, err := f.s.CreateUser(f.admin, name, r, "")
		return must(u, err)
	}
	f.mentor, f.student, f.other = user("Mina", RoleMentor), user("Sol", RoleStudent), user("Ana", RoleStudent)
	c := must(f.s.CreateCourse(f.admin, "Korean 1"))
	f.group = must(f.s.CreateGroup(f.admin, c.ID, "A"))
	for _, u := range []User{f.mentor, f.student} {
		if err := f.s.AddMember(f.admin, f.group.ID, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	f.hw = must(f.s.CreateAssignment(f.mentor, f.group.ID, "Hangul", f.now.Add(48*time.Hour)))
	return f
}

func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("error = %v, want %v", got, want)
	}
}

func TestPermissions(t *testing.T) {
	f := setup(t)
	_, err := f.s.Submit(f.other, f.hw.ID, "x")
	wantErr(t, err, ErrForbidden)
	_, err = f.s.CreateAssignment(f.student, f.group.ID, "x", f.now.Add(time.Hour))
	wantErr(t, err, ErrForbidden)
	_, err = f.s.Report(f.mentor, time.Hour)
	wantErr(t, err, ErrForbidden)
	_, err = f.s.Progress(f.other, f.student.ID)
	wantErr(t, err, ErrForbidden)
	outsider, _, _ := f.s.CreateUser(f.admin, "Jun", RoleMentor, "")
	_, err = f.s.PendingSubmissions(outsider, f.group.ID)
	wantErr(t, err, ErrForbidden)
	_, err = f.s.Progress(outsider, f.student.ID)
	wantErr(t, err, ErrForbidden)
}

func TestResubmitAndReview(t *testing.T) {
	f := setup(t)
	v1 := must(f.s.Submit(f.student, f.hw.ID, "first"))
	v2 := must(f.s.Submit(f.student, f.hw.ID, "second"))
	if v2.ID != v1.ID || v2.Version != 2 {
		t.Fatalf("resubmission = %+v", v2)
	}
	_, err := f.s.Review(f.mentor, v1.ID, 1, StatusApproved, "")
	wantErr(t, err, ErrConflict) // stale version
	must(f.s.Review(f.mentor, v1.ID, 2, StatusNeedsChanges, "check vowels"))
	f.now = f.now.Add(72 * time.Hour)
	v3 := must(f.s.Submit(f.student, f.hw.ID, "third"))
	if !v3.Late || v3.Status != StatusPending {
		t.Fatalf("late resubmission = %+v", v3)
	}
	must(f.s.Review(f.mentor, v3.ID, 3, StatusApproved, ""))
	_, err = f.s.Submit(f.student, f.hw.ID, "again")
	wantErr(t, err, ErrConflict)

	p := must(f.s.Progress(f.student, f.student.ID))
	if p.Assignments != 1 || p.Submitted != 1 || p.Approved != 1 || p.Late != 1 {
		t.Errorf("progress = %+v", p)
	}
}

func TestConcurrentSubmissionsKeepOneRecord(t *testing.T) {
	f := setup(t)
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.s.Submit(f.student, f.hw.ID, "answer"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	items := must(f.s.MyAssignments(f.student))
	if len(items) != 1 || items[0].Submission.Version != 100 {
		t.Fatalf("items = %+v", items)
	}
}

func TestConcurrentReviewsHaveOneWinner(t *testing.T) {
	f := setup(t)
	sub := must(f.s.Submit(f.student, f.hw.ID, "answer"))
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.s.Review(f.mentor, sub.ID, 1, StatusApproved, "")
			if err == nil {
				wins.Add(1)
			} else if !errors.Is(err, ErrConflict) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	r := must(f.s.Report(f.admin, 24*time.Hour))
	if wins.Load() != 1 || len(r.ReviewsByMentor) != 1 || r.ReviewsByMentor[0].Reviews != 1 {
		t.Fatalf("wins = %d, reviews = %v", wins.Load(), r.ReviewsByMentor)
	}
}

func TestReportAndAttendance(t *testing.T) {
	f := setup(t)
	if err := f.s.AddMember(f.admin, f.group.ID, f.other.ID); err != nil {
		t.Fatal(err)
	}
	must(f.s.Submit(f.student, f.hw.ID, "answer"))
	class := must(f.s.CreateSession(f.mentor, f.group.ID, "Speaking", f.now.Add(time.Hour)))
	wantErr(t, f.s.MarkAttendance(f.mentor, class.ID, f.student.ID), ErrInvalid) // not started
	f.now = f.now.Add(2 * time.Hour)
	if err := f.s.MarkAttendance(f.mentor, class.ID, f.student.ID); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(24 * time.Hour)
	r := must(f.s.Report(f.admin, 48*time.Hour))
	if len(r.InactiveStudents) != 0 {
		t.Errorf("new members must not count as inactive: %v", r.InactiveStudents)
	}
	if r.Assignments[0].Submitted != 1 || r.Assignments[0].Expected != 2 || r.Groups[0].Participation != 0.5 {
		t.Errorf("report = %+v", r)
	}
	f.now = f.now.Add(10 * 24 * time.Hour)
	r = must(f.s.Report(f.admin, 48*time.Hour))
	if len(r.InactiveStudents) != 2 {
		t.Errorf("inactive = %v", r.InactiveStudents)
	}
}

func TestDataSurvivesReopen(t *testing.T) {
	dsn := testdb.DSN(t)
	const token = "test-admin-token-0123456789"
	for run := range 2 {
		s, err := Open(dsn, time.Now) // second run must not reapply migrations
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Bootstrap(token); err != nil {
			t.Fatal(err)
		}
		admin, found, err := s.Authenticate(token)
		if err != nil || !found {
			t.Fatalf("run %d: found=%v err=%v", run, found, err)
		}
		if run == 0 {
			must(s.CreateCourse(admin, "한국어 '; DROP TABLE courses; --"))
		} else if c := must(s.Courses(admin)); len(c) != 1 || c[0].Title != "한국어 '; DROP TABLE courses; --" {
			t.Fatalf("courses = %+v", c)
		}
		s.Close()
	}
}

func TestDatabaseErrorsBecomeDomainErrors(t *testing.T) {
	f := setup(t)
	_, err := f.s.CreateGroup(f.admin, 999999, "x")
	wantErr(t, err, ErrNotFound)
	_, _, err = f.s.CreateUser(f.admin, "a", RoleStudent, "123")
	wantErr(t, err, nil)
	_, _, err = f.s.CreateUser(f.admin, "b", RoleStudent, "123")
	wantErr(t, err, ErrConflict)
	_, err = f.s.CreateCourse(f.admin, "a\x00b")
	wantErr(t, err, ErrInvalid)
}
