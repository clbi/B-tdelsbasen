package store

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// emptySchema returns the address of a schema that is removed after the test.
func emptySchema(t *testing.T) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(ctx) })
	schema := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.Exec(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec(ctx, "drop schema "+schema+" cascade") })
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func open(t *testing.T, address string) *Store {
	t.Helper()
	s, err := Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func (s *Store) mustExec(t *testing.T, sql string) {
	t.Helper()
	if _, err := s.pool.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

func (s *Store) rows(t *testing.T, table string) []string {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `select t::text from `+table+` t order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func filled(t *testing.T) *Store {
	s := open(t, emptySchema(t))
	s.mustExec(t, `insert into users (username, name) values ('anna', 'Anna Ek'), ('bo', 'Bo Ålm')`)
	s.mustExec(t, `insert into passkeys (credential_id, user_id, domain, credential) values ('key', 1, 'example.se', '{}')`)
	s.mustExec(t, `insert into articles (article_number, name, description, price_ore) values
		('IMP-501', 'Impeller "6-blad", grå', E'Rad ett\nrad två;', 34950), ('NULL', '\N', '', null)`)
	s.mustExec(t, `insert into locations (code, name) values ('A1', ''), ('=B2', 'Källaren')`)
	s.mustExec(t, `insert into stock values (1, 1, 3), (1, 2, 5)`)
	s.mustExec(t, `insert into stock_movements (article_id, location_id, user_id, kind, delta, quantity_after) values (1, 1, 2, 'adjust', 3, 3)`)
	return s
}

func backup(t *testing.T, s *Store) *zip.Reader {
	t.Helper()
	var b bytes.Buffer
	if err := s.Backup(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return archive
}

func TestRestoredRegisterIsTheSame(t *testing.T) {
	before := filled(t)
	address := emptySchema(t)
	if err := Restore(context.Background(), address, backup(t, before)); err != nil {
		t.Fatal(err)
	}
	after := open(t, address)
	for _, table := range append(slices.Clone(backupTables), "schema_migrations") {
		want, got := before.rows(t, table), after.rows(t, table)
		if len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q", table, got, want)
		}
	}
	if got := after.rows(t, "passkeys"); len(got) != 0 {
		t.Errorf("restored passkeys: %q", got)
	}
	// New rows get ids of their own.
	if _, err := after.CreateUser(context.Background(), "cia", "Cia Ro"); err != nil {
		t.Error(err)
	}
}

func TestRestoreEmptyRegister(t *testing.T) {
	address := emptySchema(t)
	if err := Restore(context.Background(), address, backup(t, open(t, emptySchema(t)))); err != nil {
		t.Fatal(err)
	}
	if u, err := open(t, address).CreateUser(context.Background(), "anna", "Anna Ek"); err != nil || u.ID != 1 {
		t.Fatal(u, err)
	}
}

func TestRestoreNeverOverwrites(t *testing.T) {
	archive := backup(t, filled(t))
	address := emptySchema(t)
	used := open(t, address)
	if err := Restore(context.Background(), address, archive); err == nil {
		t.Fatal("restored over a register")
	}
	if got := used.rows(t, "users"); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}

func TestDamagedBackupLeavesTheDatabaseEmpty(t *testing.T) {
	archive := backup(t, filled(t))
	archive.File = slices.DeleteFunc(archive.File, func(f *zip.File) bool { return f.Name == "stock.csv" })
	address := emptySchema(t)
	if err := Restore(context.Background(), address, archive); err == nil {
		t.Fatal("restored a backup without its stock")
	}
	if err := Restore(context.Background(), address, backup(t, filled(t))); err != nil {
		t.Fatalf("the failed attempt left something behind: %v", err)
	}
}

// Fails when a migration adds a table, until someone decides whether it belongs in the backup.
func TestEveryTableIsConsidered(t *testing.T) {
	s := open(t, emptySchema(t))
	rows, err := s.pool.Query(context.Background(), `select tablename::text from pg_tables where schemaname = current_schema() order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(slices.Values(append(slices.Clone(backupTables), notInBackup...)))
	if !slices.Equal(got, want) {
		t.Fatalf("the database has %v, but the backup knows of %v", got, want)
	}
}
