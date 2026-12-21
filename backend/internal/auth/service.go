package auth

import (
	"context"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

func DeleteAccount(ctx context.Context, q db.Querier, userID int) error {
	// Everything a user owns references users.id with ON DELETE CASCADE.
	_, err := q.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	return err
}
