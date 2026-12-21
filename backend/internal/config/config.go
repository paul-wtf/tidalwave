package config

import (
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func ValidEmail(value string) bool {
	return len(value) <= 254 && emailRE.MatchString(value)
}

type Settings struct {
	DatabaseURL           string
	PublicBaseURL         string
	TidalClientID         string
	TidalClientSecret     string
	TidalAuthURL          string
	TidalTokenURL         string
	TidalAPIURL           string
	FrontendURL           string
	LinkhopURL            string
	MusicBrainzURL        string
	MusicBrainzBudget     int
	DeezerURL             string
	DeezerBudget          int
	ImportMaxBytes        int64
	ImportDir             string
	RegistrationMode      string
	RegistrationAllowlist []string
	IgnoredAllowlist      []string
	SessionSecret         string
	LogLevel              string
}

func Load() (Settings, error) {
	return LoadFrom(os.LookupEnv)
}

func LoadFrom(lookup func(string) (string, bool)) (Settings, error) {
	get := func(key, def string) string {
		if v, ok := lookup("TIDALWAVE_" + key); ok {
			return v
		}
		return def
	}

	s := Settings{
		DatabaseURL:       get("DATABASE_URL", "postgresql+asyncpg://tidalwave:tidalwave@localhost:5432/tidalwave"),
		PublicBaseURL:     get("PUBLIC_BASE_URL", "http://localhost:8080"),
		TidalClientID:     get("TIDAL_CLIENT_ID", ""),
		TidalClientSecret: get("TIDAL_CLIENT_SECRET", ""),
		TidalAuthURL:      get("TIDAL_AUTH_URL", "https://login.tidal.com/authorize"),
		TidalTokenURL:     get("TIDAL_TOKEN_URL", "https://auth.tidal.com/v1/oauth2/token"),
		TidalAPIURL:       get("TIDAL_API_URL", "https://openapi.tidal.com/v2"),
		FrontendURL:       get("FRONTEND_URL", ""),
		LinkhopURL:        strings.TrimRight(strings.TrimSpace(get("LINKHOP_URL", "")), "/"),
		MusicBrainzURL:    get("MUSICBRAINZ_URL", "https://musicbrainz.org/ws/2"),
		MusicBrainzBudget: 20,
		DeezerURL:         get("DEEZER_URL", "https://api.deezer.com"),
		DeezerBudget:      50,
		ImportMaxBytes:    100 * 1024 * 1024,
		ImportDir:         get("IMPORT_DIR", ""),
		RegistrationMode:  get("REGISTRATION_MODE", "allowlist"),
		SessionSecret:     get("SESSION_SECRET", "dev-insecure-change-me"),
		LogLevel:          get("LOG_LEVEL", "INFO"),
	}

	if v, ok := lookup("TIDALWAVE_MUSICBRAINZ_BUDGET"); ok && v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return Settings{}, fmt.Errorf("invalid TIDALWAVE_MUSICBRAINZ_BUDGET: %q", v)
		}
		s.MusicBrainzBudget = n
	}

	if v, ok := lookup("TIDALWAVE_DEEZER_BUDGET"); ok && v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return Settings{}, fmt.Errorf("invalid TIDALWAVE_DEEZER_BUDGET: %q", v)
		}
		s.DeezerBudget = n
	}

	if v, ok := lookup("TIDALWAVE_IMPORT_MAX_BYTES"); ok && v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			return Settings{}, fmt.Errorf("invalid TIDALWAVE_IMPORT_MAX_BYTES: %q", v)
		}
		s.ImportMaxBytes = n
	}

	if s.RegistrationMode != "open" && s.RegistrationMode != "allowlist" {
		return Settings{}, fmt.Errorf("invalid TIDALWAVE_REGISTRATION_MODE: %q", s.RegistrationMode)
	}

	if s.LinkhopURL != "" && !strings.HasPrefix(s.LinkhopURL, "http://") && !strings.HasPrefix(s.LinkhopURL, "https://") {
		return Settings{}, fmt.Errorf("linkhop_url must start with http:// or https://")
	}

	s.RegistrationAllowlist = []string{}
	s.IgnoredAllowlist = []string{}
	if raw := get("REGISTRATION_ALLOWLIST", ""); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			entry := strings.TrimSpace(part)
			if entry == "" {
				continue
			}
			if ValidEmail(entry) {
				s.RegistrationAllowlist = append(s.RegistrationAllowlist, entry)
			} else {
				slog.Warn("ignoring allowlist entry: not an email address", "entry", entry)
				s.IgnoredAllowlist = append(s.IgnoredAllowlist, entry)
			}
		}
	}

	return s, nil
}

func (s Settings) PgxURL() string {
	return NormalizeDatabaseURL(s.DatabaseURL)
}

func NormalizeDatabaseURL(u string) string {
	u = strings.Replace(u, "postgresql+asyncpg://", "postgresql://", 1)
	u = strings.Replace(u, "postgres+asyncpg://", "postgres://", 1)
	return u
}

func ParseLogLevel(level string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
