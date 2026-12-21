package scrobble

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/auth"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type Token struct {
	ID         int        `json:"id"`
	UserID     int        `json:"-"`
	Label      *string    `json:"label"`
	TokenHash  string     `json:"-"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func TokenFromRequest(authorization, queryToken string) string {
	if authorization != "" {
		scheme, value, found := strings.Cut(strings.TrimSpace(authorization), " ")
		if found && strings.EqualFold(scheme, "token") {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed
			}
		}
		return ""
	}
	return queryToken
}

func CreateToken(ctx context.Context, q db.Querier, userID int, label *string) (Token, string, error) {
	raw, err := newUUIDv4()
	if err != nil {
		return Token{}, "", err
	}
	var tok Token
	err = q.QueryRow(ctx, `
		INSERT INTO scrobble_tokens (user_id, label, token_hash)
		VALUES ($1, $2, $3)
		RETURNING id, user_id, label, token_hash, created_at, last_used_at`,
		userID, label, hashToken(raw),
	).Scan(&tok.ID, &tok.UserID, &tok.Label, &tok.TokenHash, &tok.CreatedAt, &tok.LastUsedAt)
	if err != nil {
		return Token{}, "", err
	}
	return tok, raw, nil
}

func ListTokens(ctx context.Context, q db.Querier, userID int) ([]Token, error) {
	rows, err := q.Query(ctx, `
		SELECT id, user_id, label, token_hash, created_at, last_used_at
		FROM scrobble_tokens
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tokens := []Token{}
	for rows.Next() {
		var tok Token
		if err := rows.Scan(&tok.ID, &tok.UserID, &tok.Label, &tok.TokenHash, &tok.CreatedAt, &tok.LastUsedAt); err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tokens, nil
}

func DeleteToken(ctx context.Context, q db.Querier, userID, tokenID int) (bool, error) {
	tag, err := q.Exec(ctx, `
		DELETE FROM scrobble_tokens
		WHERE id = $1 AND user_id = $2`,
		tokenID, userID,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func MarkUsed(ctx context.Context, q db.Querier, tokenID int) error {
	_, err := q.Exec(ctx, `
		UPDATE scrobble_tokens
		SET last_used_at = NOW()
		WHERE id = $1`,
		tokenID,
	)
	return err
}

func Authenticate(ctx context.Context, q db.Querier, raw string) (*auth.User, *Token, error) {
	if raw == "" {
		return nil, nil, nil
	}
	var u auth.User
	var tok Token
	err := q.QueryRow(ctx, `
		SELECT u.id, u.username, u.tidal_user_id, u.is_admin, u.created_at,
		       u.timezone, u.discord_webhook_url, u.weekly_report_week,
		       t.id, t.user_id, t.label, t.token_hash, t.created_at, t.last_used_at
		FROM users u
		JOIN scrobble_tokens t ON t.user_id = u.id
		WHERE t.token_hash = $1`,
		hashToken(raw),
	).Scan(
		&u.ID, &u.Username, &u.TidalUserID, &u.IsAdmin, &u.CreatedAt,
		&u.Timezone, &u.DiscordWebhookURL, &u.WeeklyReportWeek,
		&tok.ID, &tok.UserID, &tok.Label, &tok.TokenHash, &tok.CreatedAt, &tok.LastUsedAt,
	)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return &u, &tok, nil
}
