package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

type User struct {
	ID                int
	Username          string
	TidalUserID       *string
	IsAdmin           bool
	CreatedAt         time.Time
	Timezone          *string
	DiscordWebhookURL *string
	WeeklyReportWeek  *time.Time
}

func (u User) TimezoneOrUTC() string {
	if u.Timezone == nil || *u.Timezone == "" {
		return "UTC"
	}
	return *u.Timezone
}

func LoadUserByID(ctx context.Context, q db.Querier, id int) (*User, error) {
	var u User
	err := q.QueryRow(ctx, `
		SELECT id, username, tidal_user_id, is_admin, created_at, timezone, discord_webhook_url, weekly_report_week
		FROM users
		WHERE id = $1`, id,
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

func OptionalUser(r *http.Request, q db.Querier, codec *SessionCodec) (*User, error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil || cookie.Value == "" {
		return nil, nil
	}
	uid, ok := codec.Decode(cookie.Value)
	if !ok {
		return nil, nil
	}
	return LoadUserByID(r.Context(), q, uid)
}
