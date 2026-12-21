package scrobble

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

var uuidV4RE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func addUser(t *testing.T, ctx context.Context, q db.Querier, username string) int {
	t.Helper()
	var id int
	if err := q.QueryRow(ctx, `INSERT INTO users (username) VALUES ($1) RETURNING id`, username).Scan(&id); err != nil {
		t.Fatalf("insert user %q: %v", username, err)
	}
	return id
}

func TestTokenFromRequest(t *testing.T) {
	cases := []struct {
		name  string
		auth  string
		query string
		want  string
	}{
		{"title case", "Token abc", "", "abc"},
		{"lower case", "token abc", "", "abc"},
		{"upper case extra spaces", "TOKEN  abc ", "", "abc"},
		{"query fallback", "", "abc", "abc"},
		{"wrong scheme ignores query", "Bearer abc", "xyz", ""},
		{"wrong scheme", "Bearer abc", "", ""},
		{"blank auth ignores query", "   ", "xyz", ""},
		{"missing both", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TokenFromRequest(tc.auth, tc.query); got != tc.want {
				t.Fatalf("TokenFromRequest(%q, %q) = %q, want %q", tc.auth, tc.query, got, tc.want)
			}
		})
	}
}

func TestCreateTokenReturnsTokenOnceAndStoresHash(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	row, raw, err := CreateToken(ctx, tx, userID, strPtr("PC"))
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if !uuidV4RE.MatchString(raw) {
		t.Fatalf("token %q is not a valid UUIDv4", raw)
	}

	var storedID int
	var storedHash string
	var storedLabel *string
	if err := tx.QueryRow(ctx, `SELECT id, token_hash, label FROM scrobble_tokens`).Scan(&storedID, &storedHash, &storedLabel); err != nil {
		t.Fatalf("select scrobble_tokens: %v", err)
	}

	sum := sha256.Sum256([]byte(raw))
	wantHash := hex.EncodeToString(sum[:])
	if storedHash != wantHash {
		t.Fatalf("stored hash = %q, want %q", storedHash, wantHash)
	}
	if raw == storedHash || (storedLabel != nil && raw == *storedLabel) {
		t.Fatalf("raw token leaked into stored fields")
	}
	if row.ID != storedID || row.Label == nil || *row.Label != "PC" {
		t.Fatalf("returned row = (%d, %v), want (%d, PC)", row.ID, row.Label, storedID)
	}
}

func TestAuthenticateFindsUserAndRejectsUnknownAndEmpty(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	created, raw, err := CreateToken(ctx, tx, userID, nil)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}

	u, tok, err := Authenticate(ctx, tx, raw)
	if err != nil {
		t.Fatalf("Authenticate valid: %v", err)
	}
	if u == nil || tok == nil || u.ID != userID || u.Username != "alice" || tok.ID != created.ID {
		t.Fatalf("Authenticate valid = (%v, %v), want user %d token %d", u, tok, userID, created.ID)
	}

	other, err := newUUIDv4()
	if err != nil {
		t.Fatalf("newUUIDv4: %v", err)
	}
	for _, bad := range []string{other, ""} {
		u, tok, err := Authenticate(ctx, tx, bad)
		if err != nil {
			t.Fatalf("Authenticate(%q): %v", bad, err)
		}
		if u != nil || tok != nil {
			t.Fatalf("Authenticate(%q) = (%v, %v), want nil", bad, u, tok)
		}
	}
}

func TestListTokensIsNewestFirstAndOnlyOwn(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	alice := addUser(t, ctx, tx, "alice")
	bob := addUser(t, ctx, tx, "bob")

	empty, err := ListTokens(ctx, tx, alice)
	if err != nil {
		t.Fatalf("ListTokens empty: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("ListTokens empty = %#v, want non-nil empty slice", empty)
	}

	first, _, err := CreateToken(ctx, tx, alice, strPtr("one"))
	if err != nil {
		t.Fatalf("CreateToken first: %v", err)
	}
	second, _, err := CreateToken(ctx, tx, alice, strPtr("two"))
	if err != nil {
		t.Fatalf("CreateToken second: %v", err)
	}
	if _, _, err := CreateToken(ctx, tx, bob, strPtr("bob's")); err != nil {
		t.Fatalf("CreateToken bob: %v", err)
	}

	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(ctx, `UPDATE scrobble_tokens SET created_at = $1 WHERE id = $2`, older, first.ID); err != nil {
		t.Fatalf("update created_at: %v", err)
	}

	got, err := ListTokens(ctx, tx, alice)
	if err != nil {
		t.Fatalf("ListTokens: %v", err)
	}
	if len(got) != 2 || *got[0].Label != "two" || *got[1].Label != "one" || got[0].ID != second.ID {
		t.Fatalf("ListTokens = %+v, want [two, one]", got)
	}
}

func TestCannotDeleteSomeoneElsesToken(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	alice := addUser(t, ctx, tx, "alice")
	bob := addUser(t, ctx, tx, "bob")

	row, _, err := CreateToken(ctx, tx, alice, nil)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}

	deleted, err := DeleteToken(ctx, tx, bob, row.ID)
	if err != nil {
		t.Fatalf("DeleteToken bob: %v", err)
	}
	if deleted {
		t.Fatalf("bob deleted alice's token")
	}

	deleted, err = DeleteToken(ctx, tx, alice, row.ID)
	if err != nil {
		t.Fatalf("DeleteToken alice: %v", err)
	}
	if !deleted {
		t.Fatalf("alice could not delete own token")
	}

	remaining, err := ListTokens(ctx, tx, alice)
	if err != nil {
		t.Fatalf("ListTokens: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining tokens = %d, want 0", len(remaining))
	}
}

func TestDeletedTokenIsRejectedAndListensStay(t *testing.T) {
	tx := testdb.BeginTx(t, "scrobble")
	ctx := context.Background()
	userID := addUser(t, ctx, tx, "alice")

	row, raw, err := CreateToken(ctx, tx, userID, nil)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}

	var listenID int
	err = tx.QueryRow(ctx, `
		INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, played_at, scrobble_token_id, source)
		VALUES ($1, 'A', 'A', 'T', 'T', $2, $3, 'scrobble')
		RETURNING id`,
		userID, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), row.ID,
	).Scan(&listenID)
	if err != nil {
		t.Fatalf("insert listen: %v", err)
	}

	if _, err := DeleteToken(ctx, tx, userID, row.ID); err != nil {
		t.Fatalf("DeleteToken: %v", err)
	}

	u, tok, err := Authenticate(ctx, tx, raw)
	if err != nil {
		t.Fatalf("Authenticate after delete: %v", err)
	}
	if u != nil || tok != nil {
		t.Fatalf("deleted token still authenticated")
	}

	var tokenID *int
	if err := tx.QueryRow(ctx, `SELECT scrobble_token_id FROM listens WHERE id = $1`, listenID).Scan(&tokenID); err != nil {
		t.Fatalf("select listen: %v", err)
	}
	if tokenID != nil {
		t.Fatalf("listen scrobble_token_id = %v, want nil", *tokenID)
	}
}
