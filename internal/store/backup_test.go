package store

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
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
	// Deleted, and its number used again.
	s.mustExec(t, `insert into articles (article_number, name, deleted_at) values ('IMP-501', 'Gammal impeller', now())`)
	s.mustExec(t, `insert into article_images (article_id, jpeg) values (1, '\xffd8000a22')`)
	s.mustExec(t, `insert into locations (code, name) values ('A1', ''), ('=B2', 'Källaren')`)
	// Deleted, and its code used again.
	s.mustExec(t, `insert into locations (code, deleted_at) values ('A1', now())`)
	s.mustExec(t, `insert into stock values (1, 1, 3), (1, 2, 5)`)
	s.mustExec(t, `insert into stock_movements (article_id, location_id, user_id, kind, delta, quantity_after) values (1, 1, 2, 'adjust', 5, 5)`)
	s.mustExec(t, `insert into stock_movements (article_id, location_id, user_id, kind, delta, quantity_after, outcome, price_ore, purchase_price_ore)
		values (1, 1, 2, 'adjust', -2, 3, 'sold', 34950, 12000)`)
	s.mustExec(t, `insert into articles (article_number, name) values ('SATS', 'Servicesats')`)
	s.mustExec(t, `insert into article_parts values (4, 1, 2), (4, 2, 1)`)
	s.mustExec(t, `insert into stock_movements (article_id, user_id, kind, delta, quantity_after, outcome, price_ore) values (4, 2, 'adjust', -1, 0, 'sold', 50000)`)
	s.mustExec(t, `insert into stock_movements (article_id, location_id, user_id, kind, delta, quantity_after, outcome, kit_movement_id)
		values (1, 1, 2, 'adjust', -2, 1, 'sold', 3)`)
	s.mustExec(t, `insert into inquiries (article_number, article_name, name, contact, message, status, closed_at) values
		('IMP-501', 'Impeller', 'Örjan Berg', '070-123 45 67', E'Passar den?\nHälsningar', 'new', null),
		('NULL', 'Annat', 'Eva', 'eva@example.se', '', 'closed', now())`)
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

func TestReplace(t *testing.T) {
	ctx := context.Background()
	before := filled(t)
	archive := backup(t, before)

	// Another server, where bo has a different id and cia is new.
	s := open(t, emptySchema(t))
	s.mustExec(t, `insert into users (username, name) values ('cia', 'Cia Ro'), ('bo', 'Bo Alm')`)
	s.mustExec(t, `insert into passkeys (credential_id, user_id, domain, credential) values ('key', 2, 'example.se', '{}')`)
	s.mustExec(t, `insert into articles (article_number, name) values ('OLD', 'Gammal'), ('IMP-501', 'Fel namn')`)
	s.mustExec(t, `insert into locations (code) values ('Z9')`)
	s.mustExec(t, `insert into stock values (1, 1, 7)`)
	s.mustExec(t, `insert into stock_movements (article_id, location_id, user_id, kind, delta, quantity_after) values (1, 1, 1, 'adjust', 7, 7)`)
	passkeys := s.rows(t, "passkeys")

	for range 2 { // the second time, everyone is there already
		if err := s.Replace(ctx, archive); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"articles", "article_images", "article_parts", "locations", "stock", "inquiries"} {
			if want, got := before.rows(t, table), s.rows(t, table); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %q, want %q", table, got, want)
			}
		}
		if got := s.rows(t, "passkeys"); !reflect.DeepEqual(got, passkeys) {
			t.Errorf("passkeys: got %q, want %q", got, passkeys)
		}
		users, err := s.Users(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, u := range users {
			names = append(names, u.Name)
		}
		if want := []string{"Anna Ek", "Bo Alm", "Cia Ro"}; !slices.Equal(names, want) {
			t.Errorf("got users %q, want %q", names, want)
		}
		var by string
		if err := s.pool.QueryRow(ctx, `select u.username from stock_movements m join users u on u.id = m.user_id
			where m.outcome = 'sold' and m.price_ore = 34950 and m.purchase_price_ore = 12000`).Scan(&by); err != nil || by != "bo" {
			t.Errorf("the sale was made by %q, %v", by, err)
		}
	}
	s.mustExec(t, `insert into articles (article_number, name) values ('NEW', 'Ny')`)
	if err := s.CreateInquiry(ctx, 1, InquiryInput{Name: "A", Contact: "070"}); err != ErrNotFound { // hidden, but the table works
		t.Errorf("got %v", err)
	}
	s.mustExec(t, `insert into inquiries (article_number, article_name, name, contact, message) values ('NEW', 'Ny', 'A', '070', '')`)
	var schemas int
	if err := s.pool.QueryRow(ctx, `select count(*) from pg_namespace where nspname like 'restore\_%'
		and exists (select from pg_class c where c.relnamespace = pg_namespace.oid and c.relname = 'stock')`).Scan(&schemas); err != nil || schemas != 0 {
		t.Errorf("%d schemas left behind, %v", schemas, err)
	}
}

func TestReplaceWithDamagedBackupChangesNothing(t *testing.T) {
	s := filled(t)
	archive := backup(t, s)
	archive.File = slices.DeleteFunc(archive.File, func(f *zip.File) bool { return f.Name == "stock.csv" })
	s.mustExec(t, `update articles set name = 'Ändrad' where id = 1`)
	want := s.rows(t, "articles")
	if err := s.Replace(context.Background(), archive); !errors.Is(err, ErrBadBackup) {
		t.Fatalf("got %v", err)
	}
	if got := s.rows(t, "articles"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBackupFromFirstSchema(t *testing.T) {
	// Users had password hashes before the second migration.
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range map[string]string{
		"users.csv":  "id,username,name,password_hash\n4,anna,Anna Ek,x\n",
		manifestName: `{"format":1,"migration":"migrations/0001_register.sql","rows":{"users":1}}`,
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(content))
	}
	z.Close()
	archive, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	s := open(t, emptySchema(t))
	s.mustExec(t, `insert into inquiries (article_number, article_name, name, contact, message) values ('IMP-501', 'Impeller', 'Eva', '070', '')`)
	if err := s.Replace(context.Background(), archive); err != nil {
		t.Fatal(err)
	}
	if got := s.rows(t, "inquiries"); len(got) != 1 {
		t.Errorf("a backup without inquiries left %q", got)
	}
	if _, err := s.UserByUsername(context.Background(), "anna"); err != nil {
		t.Fatal(err)
	}
}
