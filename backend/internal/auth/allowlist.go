package auth

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type AllowlistEntry struct {
	Email   string     `json:"email"`
	Fixed   bool       `json:"fixed"`
	AddedAt *time.Time `json:"added_at"`
	Ignored bool       `json:"ignored"`
}

var (
	ErrAlreadyListed = errors.New("already on the allowlist")
	ErrFixedEntry    = errors.New("allowlist entry is fixed")
)

func RuntimeEmails(ctx context.Context, q db.Querier) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT email FROM allowlist_entries`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	emails := []string{}
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			return nil, err
		}
		emails = append(emails, email)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return emails, nil
}

func AllowlistEntries(ctx context.Context, q db.Querier, env, ignored []string) ([]AllowlistEntry, error) {
	fixed := make(map[string]AllowlistEntry, len(ignored)+len(env))
	for _, value := range ignored {
		fixed[strings.ToLower(value)] = AllowlistEntry{
			Email:   value,
			Fixed:   true,
			Ignored: true,
		}
	}
	for _, email := range env {
		fixed[strings.ToLower(email)] = AllowlistEntry{
			Email: email,
			Fixed: true,
		}
	}

	rows, err := q.Query(ctx, `SELECT email, created_at FROM allowlist_entries`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	added := make(map[string]AllowlistEntry)
	for rows.Next() {
		var email string
		var createdAt time.Time
		if err := rows.Scan(&email, &createdAt); err != nil {
			return nil, err
		}
		key := strings.ToLower(email)
		if _, exists := fixed[key]; exists {
			continue
		}
		ts := createdAt
		added[key] = AllowlistEntry{
			Email:   email,
			Fixed:   false,
			AddedAt: &ts,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]AllowlistEntry, 0, len(fixed)+len(added))
	for _, entry := range fixed {
		out = append(out, entry)
	}
	for _, entry := range added {
		out = append(out, entry)
	}
	slices.SortFunc(out, func(a, b AllowlistEntry) int {
		return strings.Compare(strings.ToLower(a.Email), strings.ToLower(b.Email))
	})
	return out, nil
}

func AddAllowlistEntry(ctx context.Context, q db.Querier, env []string, email string) (AllowlistEntry, error) {
	key := strings.ToLower(email)
	for _, value := range env {
		if strings.ToLower(value) == key {
			return AllowlistEntry{}, ErrAlreadyListed
		}
	}

	var existingID int
	err := q.QueryRow(ctx, `SELECT id FROM allowlist_entries WHERE lower(email) = $1 LIMIT 1`, key).Scan(&existingID)
	if err == nil {
		return AllowlistEntry{}, ErrAlreadyListed
	}
	if !db.IsNotFound(err) {
		return AllowlistEntry{}, err
	}

	var storedEmail string
	var createdAt time.Time
	err = q.QueryRow(ctx, `INSERT INTO allowlist_entries (email) VALUES ($1) RETURNING email, created_at`, email).Scan(&storedEmail, &createdAt)
	if err != nil {
		return AllowlistEntry{}, err
	}
	return AllowlistEntry{
		Email:   storedEmail,
		Fixed:   false,
		AddedAt: &createdAt,
	}, nil
}

func RemoveAllowlistEntry(ctx context.Context, q db.Querier, env []string, email string) (bool, error) {
	key := strings.ToLower(email)
	for _, value := range env {
		if strings.ToLower(value) == key {
			return false, ErrFixedEntry
		}
	}

	var id int
	err := q.QueryRow(ctx, `DELETE FROM allowlist_entries WHERE lower(email) = $1 RETURNING id`, key).Scan(&id)
	if err != nil {
		if db.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
