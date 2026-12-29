// Package store keeps the register in Postgres.
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrDuplicate         = errors.New("already exists")
	ErrPriceRequired     = errors.New("an article needs a price to be visible on the web")
	ErrInsufficientStock = errors.New("not enough in stock")
	// A kit has no stock of its own: change that of its parts.
	ErrIsKit            = errors.New("the article is a kit")
	ErrHasStock         = errors.New("an article with stock of its own can't be made a kit")
	ErrNestedKit        = errors.New("a kit can't be part of another kit")
	ErrInKit            = errors.New("the article is part of a kit")
	ErrLocationNotEmpty = errors.New("there are parts at the location")
	ErrLocationTaken    = errors.New("another location has the code of the one where the article was")
	ErrWrongPicks       = errors.New("the picks are not what the kit is made of")
	ErrInvalid          = errors.New("invalid value")
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct{ pool *pgxpool.Pool }

// Open connects to the database and brings its schema up to date.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	s := &Store{pool}
	if err := s.tx(ctx, func(tx pgx.Tx) error { return migrate(ctx, tx, "") }); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

func migrationFiles() []string {
	files, err := fs.Glob(migrations, "migrations/*.sql") // sorted by name
	if err != nil {
		panic(err) // only if the pattern above is malformed
	}
	return files
}

func knownMigration(name string) bool { return slices.Contains(migrationFiles(), name) }

// migrate runs the migrations that have not been run, up to and including last, or all if last is empty.
func migrate(ctx context.Context, tx pgx.Tx, last string) error {
	// Held until commit, so that two servers starting together don't both migrate.
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(727401)`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `create table if not exists schema_migrations (name text primary key)`); err != nil {
		return err
	}
	for _, file := range migrationFiles() {
		if last != "" && file > last {
			break
		}
		tag, err := tx.Exec(ctx, `insert into schema_migrations (name) values ($1) on conflict do nothing`, file)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		sql, err := migrations.ReadFile(file)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return nil
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, fn)
}

// translate turns database errors that a caller can act on into this package's errors.
func translate(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	switch {
	case pg.Code == "23505":
		return ErrDuplicate
	case pg.Code == "23503":
		return ErrNotFound
	case pg.ConstraintName == "visible_requires_price":
		return ErrPriceRequired
	case pg.Code == "23514", pg.Code == "22003", pg.Code == "22021":
		return ErrInvalid
	}
	return err
}
