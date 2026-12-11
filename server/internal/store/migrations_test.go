package store_test

import (
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/eva-native/massive-bomj-roulette/server/internal/store/storetest"
)

func TestPrivatePoolsDowngrade(t *testing.T) {
	s := storetest.New(t)
	ctx := t.Context()
	db := stdlib.OpenDBFromPool(s.Pool)
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close migration test connection: %v", err)
		}
	}()
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.DownTo(ctx, 9); err != nil {
		t.Fatal(err)
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (discord_id, name) VALUES ('dev:judge', 'Judge')`)
	exec(`INSERT INTO events (slug, title, created_by) VALUES ('e1', 'E1', 1), ('e2', 'E2', 1)`)
	exec(`INSERT INTO games (event_id, added_by, title, hltb_hours, rating, year, special_key) VALUES
		(1, 1, 'First', 10, 70, 2024, 'smuta'),
		(2, 1, 'Other event', 10, 70, 2024, 'smuta')`)
	const duplicate = `INSERT INTO games (event_id, added_by, title, hltb_hours, rating, year, special_key)
		VALUES (1, 1, 'Duplicate', 10, 70, 2024, 'smuta')`
	exec(duplicate)
	const poster = "https://example.test/movie.png"
	exec(`INSERT INTO movies (event_id, added_by, title, poster_url) VALUES (1, 1, 'Movie', $1)`, poster)

	expectUniqueViolation := func(err error) {
		t.Helper()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "games_special_key_idx" {
			t.Fatalf("want unique violation on games_special_key_idx, got %v", err)
		}
	}
	_, err = migrations.DownTo(ctx, 8)
	expectUniqueViolation(err)

	var url string
	var poolIndex, uniqueIndex bool
	err = s.Pool.QueryRow(ctx, `SELECT poster_url, to_regclass('games_pool_idx') IS NOT NULL,
		to_regclass('games_special_key_idx') IS NOT NULL FROM movies`).Scan(&url, &poolIndex, &uniqueIndex)
	if err != nil || url != poster || !poolIndex || uniqueIndex {
		t.Fatalf("failed downgrade changed the schema or data: %q, pool=%t, unique=%t, err=%v", url, poolIndex, uniqueIndex, err)
	}

	exec(`DELETE FROM games WHERE title = 'Duplicate'`)
	if _, err := migrations.DownTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(ctx, duplicate)
	expectUniqueViolation(err)
	exec(`INSERT INTO games (event_id, added_by, title, hltb_hours, rating, year) VALUES
		(1, 1, 'Regular A', 10, 70, 2024), (1, 1, 'Regular B', 10, 70, 2024)`)
}
