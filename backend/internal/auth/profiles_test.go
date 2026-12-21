package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func strPtr(s string) *string {
	return &s
}

func TestValidNames(t *testing.T) {
	valid := []string{"ab", "a.b-c_d", strings.Repeat("A", 30), "Listener42"}
	for _, name := range valid {
		if !ValidName(name) {
			t.Errorf("ValidName(%q) = false, want true", name)
		}
	}
}

func TestInvalidNames(t *testing.T) {
	invalid := []string{"a", strings.Repeat("A", 31), "a b", "ä", "", "a/b"}
	for _, name := range invalid {
		if ValidName(name) {
			t.Errorf("ValidName(%q) = true, want false", name)
		}
	}
}

func TestSuggestName(t *testing.T) {
	cases := []struct {
		first     *string
		suggested string
	}{
		{strPtr("Ada Lovelace"), "Ada_Lovelace"},
		{strPtr("Zoë"), "Zo"},
		{nil, "listener"},
		{strPtr(""), "listener"},
		{strPtr("X"), "X_"},
		{strPtr(strings.Repeat("A", 40)), strings.Repeat("A", 30)},
		{strPtr("éé"), "listener"},
	}
	for _, tc := range cases {
		got := SuggestName(tc.first)
		if got != tc.suggested {
			t.Errorf("SuggestName(%v) = %q, want %q", tc.first, got, tc.suggested)
		}
		if !ValidName(got) {
			t.Errorf("SuggestName(%v) produced invalid name %q", tc.first, got)
		}
	}
}

func TestFirstProfileIsAdmin(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	first, err := CreateProfile(ctx, tx, "alice", strPtr("1"))
	if err != nil {
		t.Fatalf("CreateProfile(alice): %v", err)
	}
	second, err := CreateProfile(ctx, tx, "bob", nil)
	if err != nil {
		t.Fatalf("CreateProfile(bob): %v", err)
	}
	if !first.IsAdmin || second.IsAdmin {
		t.Fatalf("IsAdmin = (%v, %v), want (true, false)", first.IsAdmin, second.IsAdmin)
	}

	found, err := ProfileForTidalID(ctx, tx, "1")
	if err != nil {
		t.Fatalf("ProfileForTidalID(1): %v", err)
	}
	if found == nil || found.ID != first.ID {
		t.Fatalf("ProfileForTidalID(1) = %+v, want ID=%d", found, first.ID)
	}

	missing, err := ProfileForTidalID(ctx, tx, "2")
	if err != nil {
		t.Fatalf("ProfileForTidalID(2): %v", err)
	}
	if missing != nil {
		t.Fatalf("ProfileForTidalID(2) = %+v, want nil", missing)
	}
}

func TestNamesAreUniqueWithoutRegardToCase(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	if _, err := CreateProfile(ctx, tx, "alice", nil); err != nil {
		t.Fatalf("CreateProfile(alice): %v", err)
	}
	if _, err := CreateProfile(ctx, tx, "ALICE", nil); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("CreateProfile(ALICE) err = %v, want ErrUsernameTaken", err)
	}
	if _, err := CreateProfile(ctx, tx, "a", nil); !errors.Is(err, ErrInvalidUsername) {
		t.Fatalf("CreateProfile(a) err = %v, want ErrInvalidUsername", err)
	}
}

func TestRenameProfile(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	alice, err := CreateProfile(ctx, tx, "alice", nil)
	if err != nil {
		t.Fatalf("CreateProfile(alice): %v", err)
	}
	if _, err := CreateProfile(ctx, tx, "bob", nil); err != nil {
		t.Fatalf("CreateProfile(bob): %v", err)
	}
	if err := RenameProfile(ctx, tx, alice, "Alice"); err != nil {
		t.Fatalf("RenameProfile(Alice): %v", err)
	}
	if alice.Username != "Alice" {
		t.Fatalf("alice.Username = %q, want Alice", alice.Username)
	}
	if err := RenameProfile(ctx, tx, alice, "BOB"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("RenameProfile(BOB) err = %v, want ErrUsernameTaken", err)
	}
	if err := RenameProfile(ctx, tx, alice, "a b"); !errors.Is(err, ErrInvalidUsername) {
		t.Fatalf("RenameProfile(a b) err = %v, want ErrInvalidUsername", err)
	}
	if alice.Username != "Alice" {
		t.Fatalf("alice.Username = %q, want Alice", alice.Username)
	}
}

func TestAttachTidalSetsIDAndRepeatingIsHarmless(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	alice, err := CreateProfile(ctx, tx, "alice", nil)
	if err != nil {
		t.Fatalf("CreateProfile(alice): %v", err)
	}
	if err := AttachTidal(ctx, tx, alice, "7"); err != nil {
		t.Fatalf("AttachTidal first: %v", err)
	}
	if err := AttachTidal(ctx, tx, alice, "7"); err != nil {
		t.Fatalf("AttachTidal second: %v", err)
	}
	if alice.TidalUserID == nil || *alice.TidalUserID != "7" {
		t.Fatalf("alice.TidalUserID = %v, want 7", alice.TidalUserID)
	}
}

func TestAttachTidalTakesIDFromEmptyProfileAndDeletesIt(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	old, err := CreateProfile(ctx, tx, "old", nil)
	if err != nil {
		t.Fatalf("CreateProfile(old): %v", err)
	}
	fresh, err := CreateProfile(ctx, tx, "fresh", strPtr("7"))
	if err != nil {
		t.Fatalf("CreateProfile(fresh): %v", err)
	}
	freshID := fresh.ID

	empty, err := IsProfileEmpty(ctx, tx, freshID)
	if err != nil {
		t.Fatalf("IsProfileEmpty: %v", err)
	}
	if !empty {
		t.Fatalf("expected fresh profile to be empty")
	}

	if err := AttachTidal(ctx, tx, old, "7"); err != nil {
		t.Fatalf("AttachTidal: %v", err)
	}
	if old.TidalUserID == nil || *old.TidalUserID != "7" {
		t.Fatalf("old.TidalUserID = %v, want 7", old.TidalUserID)
	}

	gone, err := LoadUserByID(ctx, tx, freshID)
	if err != nil {
		t.Fatalf("LoadUserByID: %v", err)
	}
	if gone != nil {
		t.Fatalf("expected fresh profile %d to be deleted, still exists", freshID)
	}
}

func TestAttachTidalRefusesIDOnProfileWithData(t *testing.T) {
	insertors := []struct {
		name string
		add  func(ctx context.Context, q db.Querier, userID int) error
	}{
		{
			name: "listen",
			add: func(ctx context.Context, q db.Querier, userID int) error {
				_, err := q.Exec(ctx, `
					INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, played_at, source)
					VALUES ($1, 'A', 'A', 'T', 'T', $2, 'scrobble')`,
					userID, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				)
				return err
			},
		},
		{
			name: "scrobble_token",
			add: func(ctx context.Context, q db.Querier, userID int) error {
				_, err := q.Exec(ctx, `
					INSERT INTO scrobble_tokens (user_id, label, token_hash)
					VALUES ($1, 'pc', $2)`,
					userID, strings.Repeat("h", 64),
				)
				return err
			},
		},
		{
			name: "share",
			add: func(ctx context.Context, q db.Querier, userID int) error {
				_, err := q.Exec(ctx, `
					INSERT INTO shares (user_id, share_token)
					VALUES ($1, $2)`,
					userID, strings.Repeat("S", 43),
				)
				return err
			},
		},
		{
			name: "import",
			add: func(ctx context.Context, q db.Querier, userID int) error {
				_, err := q.Exec(ctx, `
					INSERT INTO imports (user_id, filename, source, status, read, skipped, too_short, duplicates, added)
					VALUES ($1, 'x.zip', 'spotify', 'done', 0, 0, 0, 0, 0)`,
					userID,
				)
				return err
			},
		},
	}

	for _, tc := range insertors {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			tx := testdb.BeginTx(t, "auth")

			old, err := CreateProfile(ctx, tx, "old", nil)
			if err != nil {
				t.Fatalf("CreateProfile(old): %v", err)
			}
			other, err := CreateProfile(ctx, tx, "other", strPtr("7"))
			if err != nil {
				t.Fatalf("CreateProfile(other): %v", err)
			}
			if err := tc.add(ctx, tx, other.ID); err != nil {
				t.Fatalf("insert %s: %v", tc.name, err)
			}

			empty, err := IsProfileEmpty(ctx, tx, other.ID)
			if err != nil {
				t.Fatalf("IsProfileEmpty: %v", err)
			}
			if empty {
				t.Fatalf("expected profile with %s not to be empty", tc.name)
			}

			if err := AttachTidal(ctx, tx, old, "7"); !errors.Is(err, ErrTidalIDInUse) {
				t.Fatalf("AttachTidal err = %v, want ErrTidalIDInUse", err)
			}
			if old.TidalUserID != nil {
				t.Fatalf("old.TidalUserID = %v, want nil", *old.TidalUserID)
			}
			reloaded, err := LoadUserByID(ctx, tx, other.ID)
			if err != nil {
				t.Fatalf("LoadUserByID: %v", err)
			}
			if reloaded == nil || reloaded.TidalUserID == nil || *reloaded.TidalUserID != "7" {
				t.Fatalf("other.TidalUserID = %+v, want 7", reloaded)
			}
		})
	}
}

func TestDeleteAccount(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	user, err := CreateProfile(ctx, tx, "alice", strPtr("99"))
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO listens (user_id, artist, artist_raw, track_title, track_title_raw, played_at, source)
		VALUES ($1, 'A', 'A', 'T', 'T', $2, 'scrobble')`,
		user.ID, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	); err != nil {
		t.Fatalf("insert listen: %v", err)
	}

	if err := DeleteAccount(ctx, tx, user.ID); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	loaded, err := LoadUserByID(ctx, tx, user.ID)
	if err != nil {
		t.Fatalf("LoadUserByID: %v", err)
	}
	if loaded != nil {
		t.Fatalf("expected deleted user to be nil, got %+v", loaded)
	}
}
