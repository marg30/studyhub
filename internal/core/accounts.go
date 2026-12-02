package core

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
)

// Tokens are random 256-bit values, so a plain SHA-256 is enough to store them.
// This would NOT be enough for user-chosen passwords.
func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Bootstrap creates the first admin with a token chosen by the operator.
// On a database that already has users it does nothing.
func (s *Service) Bootstrap(token string) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(727002)`); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM users)`).Scan(&exists); err != nil || exists {
			return err
		}
		if len(token) < 24 {
			return fmt.Errorf("%w: admin token needs at least 24 characters", ErrInvalid)
		}
		_, err := tx.Exec(`INSERT INTO users (name, role, token_hash, created_at) VALUES ('admin', 'admin', $1, $2)`,
			hashToken(token), s.now())
		return err
	})
}

const userColumns = `id, name, role, COALESCE(discord_id, ''), created_at`

type scanner interface{ Scan(...any) error }

func scanUser(r scanner, u *User) error {
	return r.Scan(&u.ID, &u.Name, &u.Role, &u.DiscordID, &u.CreatedAt)
}

// Authenticate reports found=false for an unknown token. err means the lookup
// itself failed.
func (s *Service) Authenticate(token string) (u User, found bool, err error) {
	err = scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE token_hash = $1`, hashToken(token)), &u)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, nil
	}
	return u, err == nil, err
}

// CreateUser registers a person and returns their API token. It is shown once.
func (s *Service) CreateUser(actor User, name string, role Role, discordID string) (User, string, error) {
	if err := adminOnly(actor); err != nil {
		return User{}, "", err
	}
	name, err := required("name", name)
	if err != nil {
		return User{}, "", err
	}
	if role != RoleAdmin && role != RoleMentor && role != RoleStudent {
		return User{}, "", fmt.Errorf("%w: unknown role %q", ErrInvalid, role)
	}
	token, err := newToken()
	if err != nil {
		return User{}, "", err
	}
	var u User
	err = scanUser(s.db.QueryRow(`INSERT INTO users (name, role, discord_id, token_hash, created_at)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5) RETURNING `+userColumns,
		name, string(role), discordID, hashToken(token), s.now()), &u)
	if err != nil {
		return User{}, "", dbErr(err)
	}
	return u, token, nil
}

func (s *Service) Users(actor User) ([]User, error) {
	if err := adminOnly(actor); err != nil {
		return nil, err
	}
	return list(s.db, func(r *sql.Rows, u *User) error { return scanUser(r, u) },
		`SELECT `+userColumns+` FROM users ORDER BY id`)
}
