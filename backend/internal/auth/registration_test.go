package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

func TestIsAllowedAndEnsureAllowed(t *testing.T) {
	allowlist := []string{"Alice@Example.com"}

	cases := []struct {
		name     string
		email    *string
		verified bool
		mode     string
		want     bool
	}{
		{"open allows nil unverified", nil, false, "open", true},
		{"open allows unlisted", strPtr("anyone@example.com"), false, "open", true},
		{"allowlist denies nil", nil, true, "allowlist", false},
		{"allowlist denies unverified", strPtr("alice@example.com"), false, "allowlist", false},
		{"allowlist allows case-insensitive match", strPtr("ALICE@example.com"), true, "allowlist", true},
		{"allowlist denies unlisted", strPtr("bob@example.com"), true, "allowlist", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsAllowed(tc.email, tc.verified, tc.mode, allowlist); got != tc.want {
				t.Errorf("IsAllowed = %v, want %v", got, tc.want)
			}
			err := EnsureAllowed(tc.email, tc.verified, tc.mode, allowlist)
			if tc.want && err != nil {
				t.Errorf("EnsureAllowed err = %v, want nil", err)
			}
			if !tc.want && !errors.Is(err, ErrRegistrationDenied) {
				t.Errorf("EnsureAllowed err = %v, want ErrRegistrationDenied", err)
			}
		})
	}
}

func TestCheckRegistrationAllowedEnvAndDB(t *testing.T) {
	ctx := context.Background()
	tx := testdb.BeginTx(t, "auth")

	env := []string{"Env@Example.com"}
	if _, err := AddAllowlistEntry(ctx, tx, env, "Runtime@Example.com"); err != nil {
		t.Fatalf("AddAllowlistEntry: %v", err)
	}

	if err := CheckRegistrationAllowed(ctx, tx, nil, false, "open", env); err != nil {
		t.Fatalf("open mode: %v", err)
	}
	if err := CheckRegistrationAllowed(ctx, tx, strPtr("env@example.com"), true, "allowlist", env); err != nil {
		t.Fatalf("env match: %v", err)
	}
	if err := CheckRegistrationAllowed(ctx, tx, strPtr("RUNTIME@example.com"), true, "allowlist", env); err != nil {
		t.Fatalf("db match: %v", err)
	}
	if err := CheckRegistrationAllowed(ctx, tx, strPtr("runtime@example.com"), false, "allowlist", env); !errors.Is(err, ErrRegistrationDenied) {
		t.Fatalf("unverified db match err = %v, want ErrRegistrationDenied", err)
	}
	if err := CheckRegistrationAllowed(ctx, tx, strPtr("stranger@example.com"), true, "allowlist", env); !errors.Is(err, ErrRegistrationDenied) {
		t.Fatalf("unlisted err = %v, want ErrRegistrationDenied", err)
	}
}
