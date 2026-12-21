package config

import (
	"log/slog"
	"reflect"
	"testing"
)

func mapLookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoadDefaults(t *testing.T) {
	s, err := LoadFrom(mapLookup(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.PgxURL() != "postgresql://tidalwave:tidalwave@localhost:5432/tidalwave" {
		t.Errorf("PgxURL = %q", s.PgxURL())
	}
	if s.PublicBaseURL != "http://localhost:8080" {
		t.Errorf("PublicBaseURL = %q", s.PublicBaseURL)
	}
	if s.MusicBrainzBudget != 20 || s.DeezerBudget != 50 {
		t.Errorf("budgets = %d, %d", s.MusicBrainzBudget, s.DeezerBudget)
	}
	if s.ImportMaxBytes != 100*1024*1024 {
		t.Errorf("ImportMaxBytes = %d", s.ImportMaxBytes)
	}
	if s.RegistrationMode != "allowlist" {
		t.Errorf("RegistrationMode = %q", s.RegistrationMode)
	}
	if s.SessionSecret != "dev-insecure-change-me" {
		t.Errorf("SessionSecret = %q", s.SessionSecret)
	}
}

func TestAllowlistAndLinkhopValidation(t *testing.T) {
	s, err := LoadFrom(mapLookup(map[string]string{
		"TIDALWAVE_REGISTRATION_ALLOWLIST": " alice@example.com , old_lastfm_user , BOB@TEST.ORG , ",
		"TIDALWAVE_LINKHOP_URL":            "https://linkhop.example///",
		"TIDALWAVE_REGISTRATION_MODE":      "open",
		"TIDALWAVE_MUSICBRAINZ_BUDGET":     "0",
		"TIDALWAVE_LOG_LEVEL":              "debug",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantKept := []string{"alice@example.com", "BOB@TEST.ORG"}
	wantIgnored := []string{"old_lastfm_user"}
	if !reflect.DeepEqual(s.RegistrationAllowlist, wantKept) {
		t.Errorf("RegistrationAllowlist = %v, want %v", s.RegistrationAllowlist, wantKept)
	}
	if !reflect.DeepEqual(s.IgnoredAllowlist, wantIgnored) {
		t.Errorf("IgnoredAllowlist = %v, want %v", s.IgnoredAllowlist, wantIgnored)
	}
	if s.LinkhopURL != "https://linkhop.example" {
		t.Errorf("LinkhopURL = %q", s.LinkhopURL)
	}
	if s.MusicBrainzBudget != 0 {
		t.Errorf("MusicBrainzBudget = %d", s.MusicBrainzBudget)
	}
	if ParseLogLevel(s.LogLevel) != slog.LevelDebug {
		t.Errorf("ParseLogLevel(%q) != debug", s.LogLevel)
	}
}

func TestInvalidSettings(t *testing.T) {
	cases := []map[string]string{
		{"TIDALWAVE_LINKHOP_URL": "ftp://example.com"},
		{"TIDALWAVE_REGISTRATION_MODE": "closed"},
		{"TIDALWAVE_MUSICBRAINZ_BUDGET": "-1"},
		{"TIDALWAVE_DEEZER_BUDGET": "abc"},
		{"TIDALWAVE_IMPORT_MAX_BYTES": "0"},
	}
	for _, env := range cases {
		if _, err := LoadFrom(mapLookup(env)); err == nil {
			t.Errorf("expected error for %v, got nil", env)
		}
	}
}
