package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	"github.com/paul-wtf/tidalwave/backend/internal/config"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

const ExpectedAlembicHead = "b9c3e5f17a42"

func Migrate(ctx context.Context, databaseURL string) error {
	pgxCfg, err := pgx.ParseConfig(config.NormalizeDatabaseURL(databaseURL))
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	sqldb := stdlib.OpenDB(*pgxCfg)
	defer sqldb.Close()

	if err := adoptAlembic(ctx, sqldb); err != nil {
		return err
	}

	subFS, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("migrations fs: %w", err)
	}
	provider, err := goose.NewProvider(database.DialectPostgres, sqldb, subFS)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	for _, r := range results {
		slog.Info("applied migration", "version", r.Source.Version, "path", r.Source.Path, "duration", r.Duration)
	}
	return nil
}

func adoptAlembic(ctx context.Context, sqldb *sql.DB) error {
	tx, err := sqldb.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin adopt tx: %w", err)
	}
	defer tx.Rollback()

	var hasAlembic, hasGoose bool
	err = tx.QueryRowContext(
		ctx,
		`SELECT to_regclass('public.alembic_version') IS NOT NULL,
		        to_regclass('public.goose_db_version') IS NOT NULL`,
	).Scan(&hasAlembic, &hasGoose)
	if err != nil {
		return fmt.Errorf("check migration tables: %w", err)
	}

	if !hasAlembic || hasGoose {
		return nil
	}

	rows, err := tx.QueryContext(ctx, `SELECT version_num FROM public.alembic_version`)
	if err != nil {
		return fmt.Errorf("read alembic_version: %w", err)
	}
	var versions []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return fmt.Errorf("scan alembic_version: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate alembic_version: %w", err)
	}
	rows.Close()

	if len(versions) != 1 || versions[0] != ExpectedAlembicHead {
		return fmt.Errorf(
			"alembic_version is %v, expected [%s]; run the last Python release's alembic upgrade head first",
			versions, ExpectedAlembicHead,
		)
	}

	store, err := database.NewStore(database.DialectPostgres, goose.DefaultTablename)
	if err != nil {
		return fmt.Errorf("goose store: %w", err)
	}
	if err := store.CreateVersionTable(ctx, tx); err != nil {
		return fmt.Errorf("create goose_db_version: %w", err)
	}
	if err := store.Insert(ctx, tx, database.InsertRequest{Version: 0}); err != nil {
		return fmt.Errorf("insert goose version 0: %w", err)
	}
	if err := store.Insert(ctx, tx, database.InsertRequest{Version: 1}); err != nil {
		return fmt.Errorf("insert goose version 1: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE public.alembic_version`); err != nil {
		return fmt.Errorf("drop alembic_version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit adopt tx: %w", err)
	}
	slog.Info("adopted alembic database into goose", "alembic_revision", ExpectedAlembicHead, "goose_version", 1)
	return nil
}

func IsNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
