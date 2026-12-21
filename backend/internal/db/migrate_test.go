package db_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/paul-wtf/tidalwave/backend/internal/db"
	"github.com/paul-wtf/tidalwave/backend/internal/testdb"
)

type schemaSnapshot struct {
	Columns     [][]string
	Indexes     [][]string
	Constraints [][]string
}

func readSchema(t *testing.T, ctx context.Context, dbURL string) schemaSnapshot {
	t.Helper()
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect %s: %v", dbURL, err)
	}
	defer conn.Close(ctx)

	var snap schemaSnapshot

	rows, err := conn.Query(ctx, `
		SELECT table_name, column_name, data_type,
		       COALESCE(character_maximum_length::text, ''),
		       is_nullable,
		       COALESCE(column_default, '')
		FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND table_name NOT IN ('alembic_version', 'goose_db_version')
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatalf("query columns: %v", err)
	}
	for rows.Next() {
		var a, b, c, d, e, f string
		if err := rows.Scan(&a, &b, &c, &d, &e, &f); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		snap.Columns = append(snap.Columns, []string{a, b, c, d, e, f})
	}
	rows.Close()

	rows, err = conn.Query(ctx, `
		SELECT indexname, indexdef
		FROM pg_indexes
		WHERE schemaname = 'public'
		  AND tablename NOT IN ('alembic_version', 'goose_db_version')
		ORDER BY 1`)
	if err != nil {
		t.Fatalf("query indexes: %v", err)
	}
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			t.Fatalf("scan index: %v", err)
		}
		snap.Indexes = append(snap.Indexes, []string{a, b})
	}
	rows.Close()

	rows, err = conn.Query(ctx, `
		SELECT c.conrelid::regclass::text, c.conname, pg_get_constraintdef(c.oid)
		FROM pg_constraint c
		JOIN pg_namespace n ON n.oid = c.connamespace
		WHERE n.nspname = 'public'
		  AND c.conrelid::regclass::text NOT IN ('alembic_version', 'goose_db_version')
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatalf("query constraints: %v", err)
	}
	for rows.Next() {
		var a, b, c string
		if err := rows.Scan(&a, &b, &c); err != nil {
			t.Fatalf("scan constraint: %v", err)
		}
		snap.Constraints = append(snap.Constraints, []string{a, b, c})
	}
	rows.Close()

	return snap
}

func TestMigrateFreshAndIdempotent(t *testing.T) {
	ctx := context.Background()
	freshURL, err := testdb.DeriveDBURL(testdb.BaseURL(), "tidalwave_test_migrate_fresh")
	if err != nil {
		t.Fatal(err)
	}
	if err := testdb.DropDatabase(ctx, freshURL); err != nil {
		t.Fatal(err)
	}
	if err := testdb.EnsureDatabase(ctx, freshURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testdb.DropDatabase(context.Background(), freshURL) })

	if err := db.Migrate(ctx, freshURL); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := db.Migrate(ctx, freshURL); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	snap := readSchema(t, ctx, freshURL)
	if len(snap.Columns) == 0 {
		t.Fatal("expected tables to be created")
	}
}

func TestMigrateWrongAlembicRevisionFails(t *testing.T) {
	ctx := context.Background()
	badURL, err := testdb.DeriveDBURL(testdb.BaseURL(), "tidalwave_test_migrate_bad_alembic")
	if err != nil {
		t.Fatal(err)
	}
	if err := testdb.DropDatabase(ctx, badURL); err != nil {
		t.Fatal(err)
	}
	if err := testdb.EnsureDatabase(ctx, badURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testdb.DropDatabase(context.Background(), badURL) })

	conn, err := pgx.Connect(ctx, badURL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `CREATE TABLE public.alembic_version (version_num varchar(32) PRIMARY KEY); INSERT INTO public.alembic_version VALUES ('deadbeef');`)
	conn.Close(ctx)
	if err != nil {
		t.Fatal(err)
	}

	err = db.Migrate(ctx, badURL)
	if err == nil {
		t.Fatal("expected error for wrong alembic revision, got nil")
	}
	if !strings.Contains(err.Error(), db.ExpectedAlembicHead) {
		t.Errorf("error %q should mention expected revision %s", err.Error(), db.ExpectedAlembicHead)
	}
}

func TestMigrateAdoptsAlembicDatabase(t *testing.T) {
	ctx := context.Background()

	freshURL, err := testdb.DeriveDBURL(testdb.BaseURL(), "tidalwave_test_goose_ref")
	if err != nil {
		t.Fatal(err)
	}
	alembicURL, err := testdb.DeriveDBURL(testdb.BaseURL(), "tidalwave_test_alembic_adopt")
	if err != nil {
		t.Fatal(err)
	}

	for _, u := range []string{freshURL, alembicURL} {
		if err := testdb.DropDatabase(ctx, u); err != nil {
			t.Fatal(err)
		}
		if err := testdb.EnsureDatabase(ctx, u); err != nil {
			t.Fatal(err)
		}
		uCopy := u
		t.Cleanup(func() { _ = testdb.DropDatabase(context.Background(), uCopy) })
	}

	if err := db.Migrate(ctx, freshURL); err != nil {
		t.Fatalf("fresh goose migrate: %v", err)
	}

	_, thisFile, _, _ := runtime.Caller(0)
	baselinePath := filepath.Join(filepath.Dir(thisFile), "migrations", "00001_baseline.sql")
	baselineBytes, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatalf("read baseline sql: %v", err)
	}
	baselineSQL := strings.TrimPrefix(string(baselineBytes), "-- +goose Up\n")

	seedConn, err := pgx.Connect(ctx, alembicURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seedConn.Exec(ctx, baselineSQL); err != nil {
		seedConn.Close(ctx)
		t.Fatalf("seed alembic schema: %v", err)
	}
	if _, err := seedConn.Exec(ctx, `CREATE TABLE public.alembic_version (version_num varchar(32) PRIMARY KEY)`); err != nil {
		seedConn.Close(ctx)
		t.Fatalf("create alembic_version: %v", err)
	}
	_, err = seedConn.Exec(ctx, `INSERT INTO public.alembic_version VALUES ($1)`, db.ExpectedAlembicHead)
	seedConn.Close(ctx)
	if err != nil {
		t.Fatalf("seed alembic_version: %v", err)
	}

	if err := db.Migrate(ctx, alembicURL); err != nil {
		t.Fatalf("adopt migrate: %v", err)
	}

	// Verify alembic_version was dropped and goose_db_version has versions 0 and 1.
	conn, err := pgx.Connect(ctx, alembicURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)

	var hasAlembic bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass('public.alembic_version') IS NOT NULL`).Scan(&hasAlembic); err != nil {
		t.Fatal(err)
	}
	if hasAlembic {
		t.Fatal("alembic_version should have been dropped")
	}

	var versions []int64
	rows, err := conn.Query(ctx, `SELECT version_id FROM public.goose_db_version ORDER BY version_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		versions = append(versions, v)
	}
	rows.Close()
	if !reflect.DeepEqual(versions, []int64{0, 1}) {
		t.Fatalf("goose_db_version versions = %v, want [0 1]", versions)
	}

	freshSnap := readSchema(t, ctx, freshURL)
	adoptedSnap := readSchema(t, ctx, alembicURL)
	if !reflect.DeepEqual(freshSnap.Columns, adoptedSnap.Columns) {
		for i := 0; i < len(freshSnap.Columns) && i < len(adoptedSnap.Columns); i++ {
			if !reflect.DeepEqual(freshSnap.Columns[i], adoptedSnap.Columns[i]) {
				t.Errorf("column diff [%d]:\n  fresh:   %q\n  adopted: %q", i, freshSnap.Columns[i], adoptedSnap.Columns[i])
			}
		}
		t.Fatalf("columns differ: fresh=%d adopted=%d", len(freshSnap.Columns), len(adoptedSnap.Columns))
	}
	if !reflect.DeepEqual(freshSnap.Indexes, adoptedSnap.Indexes) {
		for i := 0; i < len(freshSnap.Indexes) && i < len(adoptedSnap.Indexes); i++ {
			if !reflect.DeepEqual(freshSnap.Indexes[i], adoptedSnap.Indexes[i]) {
				t.Errorf("index diff [%d]:\n  fresh:   %q\n  adopted: %q", i, freshSnap.Indexes[i], adoptedSnap.Indexes[i])
			}
		}
		t.Fatalf("indexes differ: fresh=%d adopted=%d", len(freshSnap.Indexes), len(adoptedSnap.Indexes))
	}
	if !reflect.DeepEqual(freshSnap.Constraints, adoptedSnap.Constraints) {
		for i := 0; i < len(freshSnap.Constraints) && i < len(adoptedSnap.Constraints); i++ {
			if !reflect.DeepEqual(freshSnap.Constraints[i], adoptedSnap.Constraints[i]) {
				t.Errorf("constraint diff [%d]:\n  fresh:   %q\n  adopted: %q", i, freshSnap.Constraints[i], adoptedSnap.Constraints[i])
			}
		}
		t.Fatalf("constraints differ: fresh=%d adopted=%d", len(freshSnap.Constraints), len(adoptedSnap.Constraints))
	}
}
