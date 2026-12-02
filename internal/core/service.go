package core

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"studyhub/internal/pq"
	"studyhub/migrations"
)

const maxContent = 20_000

// Service applies the business rules on top of PostgreSQL. Concurrency safety
// comes from single-statement updates, transactions and table constraints,
// so several server instances can share one database.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// Open connects to PostgreSQL and applies pending migrations.
func Open(dsn string, now func() time.Time) (*Service, error) {
	db, err := sql.Open("libpq", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	db.SetConnMaxIdleTime(5 * time.Minute)
	s := &Service{db: db, now: now}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Service) Close() error { return s.db.Close() }

// Ping reports whether the database answers.
func (s *Service) Ping() error { return s.db.Ping() }

func (s *Service) migrate() error {
	files, err := fs.Glob(migrations.Files, "*.sql") // sorted by name
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		// The lock stops two instances from migrating at the same time.
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(727001)`); err != nil {
			return err
		}
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY)`); err != nil {
			return err
		}
		for _, name := range files {
			var done bool
			if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
				return err
			}
			if done {
				continue
			}
			body, err := migrations.Files.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(string(body)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if _, err := tx.Exec(`INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
				return err
			}
		}
		return nil
	})
}

// tx commits when fn succeeds and rolls back otherwise.
func (s *Service) tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// dbErr translates database errors into the domain errors callers understand,
// without leaking table or constraint names.
func dbErr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if errors.Is(err, pq.ErrNUL) {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	var pe *pq.Error
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505":
			return fmt.Errorf("%w: already exists", ErrConflict)
		case "23503":
			return fmt.Errorf("%w: referenced record", ErrNotFound)
		case "23514":
			return fmt.Errorf("%w: value rejected", ErrInvalid)
		}
	}
	return err
}

// list runs a query and scans every row. It never returns a nil slice.
func list[T any](db *sql.DB, scan func(*sql.Rows, *T) error, q string, args ...any) ([]T, error) {
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func required(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > maxContent {
		return "", fmt.Errorf("%w: %s must have 1 to %d bytes", ErrInvalid, field, maxContent)
	}
	return v, nil
}

func adminOnly(actor User) error {
	if actor.Role != RoleAdmin {
		return fmt.Errorf("%w: admin role required", ErrForbidden)
	}
	return nil
}

func (s *Service) isMember(groupID, userID int64) (ok bool, err error) {
	err = s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM group_members WHERE group_id = $1 AND user_id = $2)`,
		groupID, userID).Scan(&ok)
	return ok, err
}

// staffOf allows admins, and mentors who belong to the group.
func (s *Service) staffOf(actor User, groupID int64) error {
	var exists bool
	if err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM groups WHERE id = $1)`, groupID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: group %d", ErrNotFound, groupID)
	}
	if actor.Role == RoleAdmin {
		return nil
	}
	if actor.Role == RoleMentor {
		member, err := s.isMember(groupID, actor.ID)
		if err != nil || member {
			return err
		}
	}
	return fmt.Errorf("%w: you do not mentor this group", ErrForbidden)
}
