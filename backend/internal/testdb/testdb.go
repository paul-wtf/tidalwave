package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/paul-wtf/tidalwave/backend/internal/config"
	"github.com/paul-wtf/tidalwave/backend/internal/db"
)

const defaultTestURL = "postgresql://tidalwave:tidalwave@localhost:5432/tidalwave_test"

var nonIdentRE = regexp.MustCompile(`[^a-z0-9_]+`)

type packageDB struct {
	once sync.Once
	url  string
	pool *pgxpool.Pool
	err  error
}

var (
	pkgMu  sync.Mutex
	pkgDBs = map[string]*packageDB{}
)

func BaseURL() string {
	raw := os.Getenv("TIDALWAVE_TEST_DATABASE_URL")
	if raw == "" {
		raw = defaultTestURL
	}
	return config.NormalizeDatabaseURL(raw)
}

func DeriveDBURL(baseURL, dbName string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	u.Path = "/" + dbName
	return u.String(), nil
}

func EnsureDatabase(ctx context.Context, dbURL string) error {
	cfg, err := pgx.ParseConfig(dbURL)
	if err != nil {
		return fmt.Errorf("parse test db url: %w", err)
	}
	dbName := cfg.Database
	adminCfg := cfg.Copy()
	adminCfg.Database = "postgres"

	conn, err := pgx.ConnectConfig(ctx, adminCfg)
	if err != nil {
		return fmt.Errorf("connect admin db: %w", err)
	}
	defer conn.Close(ctx)

	var exists int
	err = conn.QueryRow(ctx, `SELECT 1 FROM pg_database WHERE datname = $1`, dbName).Scan(&exists)
	if err == nil {
		return nil
	}
	if !db.IsNotFound(err) {
		return fmt.Errorf("check database %q: %w", dbName, err)
	}
	if _, err := conn.Exec(ctx, fmt.Sprintf(`CREATE DATABASE "%s"`, strings.ReplaceAll(dbName, `"`, `""`))); err != nil {
		return fmt.Errorf("create database %q: %w", dbName, err)
	}
	return nil
}

func DropDatabase(ctx context.Context, dbURL string) error {
	cfg, err := pgx.ParseConfig(dbURL)
	if err != nil {
		return err
	}
	dbName := cfg.Database
	adminCfg := cfg.Copy()
	adminCfg.Database = "postgres"

	conn, err := pgx.ConnectConfig(ctx, adminCfg)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	_, err = conn.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, strings.ReplaceAll(dbName, `"`, `""`)))
	return err
}

func OpenPool(t *testing.T, pkgKey string) (*pgxpool.Pool, string) {
	t.Helper()
	safe := nonIdentRE.ReplaceAllString(strings.ToLower(pkgKey), "_")
	dbName := "tidalwave_test_" + safe

	pkgMu.Lock()
	entry, ok := pkgDBs[dbName]
	if !ok {
		entry = &packageDB{}
		pkgDBs[dbName] = entry
	}
	pkgMu.Unlock()

	entry.once.Do(func() {
		ctx := context.Background()
		targetURL, err := DeriveDBURL(BaseURL(), dbName)
		if err != nil {
			entry.err = err
			return
		}
		if err := DropDatabase(ctx, targetURL); err != nil {
			entry.err = err
			return
		}
		if err := EnsureDatabase(ctx, targetURL); err != nil {
			entry.err = err
			return
		}
		if err := db.Migrate(ctx, targetURL); err != nil {
			entry.err = err
			return
		}
		pool, err := db.OpenPool(ctx, targetURL)
		if err != nil {
			entry.err = err
			return
		}
		entry.url = targetURL
		entry.pool = pool
	})

	if entry.err != nil {
		t.Fatalf("setup test db %s: %v", dbName, entry.err)
	}
	return entry.pool, entry.url
}

func BeginTx(t *testing.T, pkgKey string) pgx.Tx {
	t.Helper()
	pool, _ := OpenPool(t, pkgKey)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(context.Background())
	})
	return tx
}
