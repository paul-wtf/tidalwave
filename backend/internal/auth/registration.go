package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

var ErrRegistrationDenied = errors.New("registration denied")

func IsAllowed(email *string, emailVerified bool, mode string, allowlist []string) bool {
	if mode == "open" {
		return true
	}
	if email == nil || !emailVerified {
		return false
	}
	key := strings.ToLower(*email)
	for _, entry := range allowlist {
		if strings.ToLower(entry) == key {
			return true
		}
	}
	return false
}

func EnsureAllowed(email *string, emailVerified bool, mode string, allowlist []string) error {
	if !IsAllowed(email, emailVerified, mode, allowlist) {
		return ErrRegistrationDenied
	}
	return nil
}

func CheckRegistrationAllowed(ctx context.Context, q db.Querier, email *string, emailVerified bool, mode string, envAllowlist []string) error {
	if mode == "open" {
		return nil
	}
	if IsAllowed(email, emailVerified, mode, envAllowlist) {
		return nil
	}
	runtime, err := RuntimeEmails(ctx, q)
	if err != nil {
		return err
	}
	return EnsureAllowed(email, emailVerified, mode, runtime)
}
