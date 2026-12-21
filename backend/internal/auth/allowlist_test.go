package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestAllowlistAddRemoveAndEntries(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	env := []string{"Fixed@Example.com"}
	ignored := []string{"not-an-email"}

	entry, err := AddAllowlistEntry(ctx, tx, env, "Alice@Example.com")
	if err != nil {
		t.Fatalf("AddAllowlistEntry: %v", err)
	}
	if entry.Email != "Alice@Example.com" || entry.Fixed || entry.Ignored || entry.AddedAt == nil {
		t.Fatalf("unexpected entry: %+v", entry)
	}

	if _, err := AddAllowlistEntry(ctx, tx, env, "alice@example.com"); !errors.Is(err, ErrAlreadyListed) {
		t.Fatalf("duplicate DB add err = %v, want ErrAlreadyListed", err)
	}
	if _, err := AddAllowlistEntry(ctx, tx, env, "fixed@example.com"); !errors.Is(err, ErrAlreadyListed) {
		t.Fatalf("duplicate env add err = %v, want ErrAlreadyListed", err)
	}

	emails, err := RuntimeEmails(ctx, tx)
	if err != nil {
		t.Fatalf("RuntimeEmails: %v", err)
	}
	if len(emails) != 1 || emails[0] != "Alice@Example.com" {
		t.Fatalf("RuntimeEmails = %v, want [Alice@Example.com]", emails)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO allowlist_entries (email) VALUES ('fixed@example.com')`); err != nil {
		t.Fatalf("seed overlapping row: %v", err)
	}

	list, err := AllowlistEntries(ctx, tx, env, ignored)
	if err != nil {
		t.Fatalf("AllowlistEntries: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("len(AllowlistEntries) = %d, want 3: %+v", len(list), list)
	}
	if list[0].Email != "Alice@Example.com" || list[0].Fixed || list[0].Ignored || list[0].AddedAt == nil {
		t.Errorf("list[0] = %+v", list[0])
	}
	if list[1].Email != "Fixed@Example.com" || !list[1].Fixed || list[1].Ignored || list[1].AddedAt != nil {
		t.Errorf("list[1] = %+v", list[1])
	}
	if list[2].Email != "not-an-email" || !list[2].Fixed || !list[2].Ignored || list[2].AddedAt != nil {
		t.Errorf("list[2] = %+v", list[2])
	}

	if _, err := RemoveAllowlistEntry(ctx, tx, env, "FIXED@example.com"); !errors.Is(err, ErrFixedEntry) {
		t.Fatalf("RemoveAllowlistEntry(fixed) err = %v, want ErrFixedEntry", err)
	}

	removed, err := RemoveAllowlistEntry(ctx, tx, env, "alice@example.com")
	if err != nil {
		t.Fatalf("RemoveAllowlistEntry(alice): %v", err)
	}
	if !removed {
		t.Fatalf("RemoveAllowlistEntry(alice) = false, want true")
	}

	removed, err = RemoveAllowlistEntry(ctx, tx, env, "missing@example.com")
	if err != nil {
		t.Fatalf("RemoveAllowlistEntry(missing): %v", err)
	}
	if removed {
		t.Fatalf("RemoveAllowlistEntry(missing) = true, want false")
	}
}
