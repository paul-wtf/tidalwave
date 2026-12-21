package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const FallbackName = "listener"

var (
	nameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{2,30}$`)

	ErrInvalidUsername = errors.New("invalid username")
	ErrUsernameTaken   = errors.New("username already taken")
	ErrTidalIDInUse    = errors.New("tidal id already in use")
)

func ValidName(name string) bool {
	return nameRE.MatchString(name)
}

func SuggestName(firstName *string) string {
	if firstName == nil {
		return FallbackName
	}
	trimmed := strings.TrimSpace(*firstName)
	var b strings.Builder
	inSpace := false
	for _, r := range trimmed {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte('_')
				inSpace = true
			}
			continue
		}
		inSpace = false
		if isNameChar(r) {
			b.WriteRune(r)
		}
	}
	cleaned := b.String()
	if cleaned == "" {
		return FallbackName
	}
	if len(cleaned) > 30 {
		cleaned = cleaned[:30]
	}
	if len(cleaned) < 2 {
		cleaned += "_"
	}
	return cleaned
}

func isNameChar(r rune) bool {
	return (r >= 'A' && r <= 'Z') ||
		(r >= 'a' && r <= 'z') ||
		(r >= '0' && r <= '9') ||
		r == '_' || r == '.' || r == '-'
}

func nameTaken(ctx context.Context, q db.Querier, name string, besides *int) (bool, error) {
	var id int
	var err error
	if besides != nil {
		err = q.QueryRow(ctx,
			`SELECT id FROM users WHERE lower(username) = $1 AND id != $2 LIMIT 1`,
			strings.ToLower(name), *besides,
		).Scan(&id)
	} else {
		err = q.QueryRow(ctx,
			`SELECT id FROM users WHERE lower(username) = $1 LIMIT 1`,
			strings.ToLower(name),
		).Scan(&id)
	}
	if err != nil {
		if db.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func CreateProfile(ctx context.Context, q db.Querier, username string, tidalUserID *string) (*User, error) {
	if !ValidName(username) {
		return nil, ErrInvalidUsername
	}
	taken, err := nameTaken(ctx, q, username, nil)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrUsernameTaken
	}

	var count int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return nil, err
	}
	isFirst := count == 0

	var u User
	err = q.QueryRow(ctx, `
		INSERT INTO users (username, tidal_user_id, is_admin)
		VALUES ($1, $2, $3)
		RETURNING id, username, tidal_user_id, is_admin, created_at, timezone, discord_webhook_url, weekly_report_week`,
		username, tidalUserID, isFirst,
	).Scan(
		&u.ID, &u.Username, &u.TidalUserID, &u.IsAdmin,
		&u.CreatedAt, &u.Timezone, &u.DiscordWebhookURL, &u.WeeklyReportWeek,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func ProfileForTidalID(ctx context.Context, q db.Querier, tidalUserID string) (*User, error) {
	var u User
	err := q.QueryRow(ctx, `
		SELECT id, username, tidal_user_id, is_admin, created_at, timezone, discord_webhook_url, weekly_report_week
		FROM users
		WHERE tidal_user_id = $1`, tidalUserID,
	).Scan(
		&u.ID, &u.Username, &u.TidalUserID, &u.IsAdmin,
		&u.CreatedAt, &u.Timezone, &u.DiscordWebhookURL, &u.WeeklyReportWeek,
	)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func RenameProfile(ctx context.Context, q db.Querier, user *User, name string) error {
	if !ValidName(name) {
		return ErrInvalidUsername
	}
	taken, err := nameTaken(ctx, q, name, &user.ID)
	if err != nil {
		return err
	}
	if taken {
		return ErrUsernameTaken
	}
	if _, err := q.Exec(ctx, `UPDATE users SET username = $1 WHERE id = $2`, name, user.ID); err != nil {
		return err
	}
	user.Username = name
	return nil
}

func IsProfileEmpty(ctx context.Context, q db.Querier, userID int) (bool, error) {
	var empty bool
	err := q.QueryRow(ctx, `
		SELECT NOT (
			EXISTS (SELECT 1 FROM listens WHERE user_id = $1) OR
			EXISTS (SELECT 1 FROM scrobble_tokens WHERE user_id = $1) OR
			EXISTS (SELECT 1 FROM shares WHERE user_id = $1) OR
			EXISTS (SELECT 1 FROM imports WHERE user_id = $1)
		)`, userID,
	).Scan(&empty)
	if err != nil {
		return false, err
	}
	return empty, nil
}

func AttachTidal(ctx context.Context, q db.Querier, user *User, tidalUserID string) error {
	if user.TidalUserID != nil && *user.TidalUserID == tidalUserID {
		return nil
	}
	holder, err := ProfileForTidalID(ctx, q, tidalUserID)
	if err != nil {
		return err
	}
	if holder != nil {
		empty, err := IsProfileEmpty(ctx, q, holder.ID)
		if err != nil {
			return err
		}
		if !empty {
			return ErrTidalIDInUse
		}
		if _, err := q.Exec(ctx, `DELETE FROM users WHERE id = $1`, holder.ID); err != nil {
			return err
		}
	}
	if _, err := q.Exec(ctx, `UPDATE users SET tidal_user_id = $1 WHERE id = $2`, tidalUserID, user.ID); err != nil {
		return err
	}
	id := tidalUserID
	user.TidalUserID = &id
	return nil
}
