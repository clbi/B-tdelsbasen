package store

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// A backup is a zip file with one CSV file per table and a manifest that says
// which version of the schema they come from.

// backupTables are listed so that a table comes after those it refers to.
var backupTables = []string{"users", "articles", "article_images", "article_parts", "locations", "stock", "stock_movements", "inquiries"}

// notInBackup holds what lets people in, and the key to the mail service. A lost
// backup must not contain it, and
// restoring an old backup must not let in a device that was shut out since.
var notInBackup = []string{"passkeys", "sessions", "app_connections", "one_time_tokens", "mail_settings", "schema_migrations"}

var (
	ErrBadBackup   = errors.New("not a complete backup of the register")
	ErrNewerBackup = errors.New("the backup is from a newer version of this program")
)

const (
	backupFormat   = 1
	maxBackupBytes = 1 << 30 // unpacked
	manifestName   = "manifest.json"
)

type manifest struct {
	Format    int              `json:"format"`
	CreatedAt time.Time        `json:"created_at"`
	Migration string           `json:"migration"`
	Rows      map[string]int64 `json:"rows"`
}

// Backup writes the register to w as it is at one moment.
func (s *Store) Backup(ctx context.Context, w io.Writer) error {
	archive := zip.NewWriter(w)
	m := manifest{Format: backupFormat, CreatedAt: time.Now().UTC(), Rows: map[string]int64{}}
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select max(name) from schema_migrations`).Scan(&m.Migration); err != nil {
			return err
		}
		for _, table := range backupTables {
			file, err := archive.Create(table + ".csv")
			if err != nil {
				return err
			}
			tag, err := tx.Conn().PgConn().CopyTo(ctx, file, `copy `+table+` to stdout with (format csv, header)`)
			if err != nil {
				return fmt.Errorf("%s: %w", table, err)
			}
			m.Rows[table] = tag.RowsAffected()
		}
		return nil
	})
	if err != nil {
		return err
	}
	file, err := archive.Create(manifestName)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(file).Encode(m); err != nil {
		return err
	}
	return archive.Close()
}

// Restore fills an empty database from a backup, or leaves it empty.
func Restore(ctx context.Context, url string, backup *zip.Reader) error {
	m, err := readManifest(backup)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var used bool
		if err := tx.QueryRow(ctx, `select exists (select from pg_tables where schemaname = current_schema())`).Scan(&used); err != nil {
			return err
		}
		if used {
			return errors.New("the database is not empty: restore to a new one")
		}
		return load(ctx, tx, backup, m)
	})
}

// load creates the tables in the current schema and fills them.
func load(ctx context.Context, tx pgx.Tx, backup *zip.Reader, m manifest) error {
	// The rows fit the schema they were saved from. Later migrations then change them like any others.
	if err := migrate(ctx, tx, m.Migration); err != nil {
		return err
	}
	for _, table := range backupTables {
		rows, ok := m.Rows[table]
		if !ok {
			continue // the table is newer than the backup
		}
		if err := restoreTable(ctx, tx, backup, table, rows); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrBadBackup, table, err)
		}
	}
	return migrate(ctx, tx, "")
}

// Replace changes the register to what the backup holds, or changes nothing.
// Accounts are only added, never removed or changed, so that everyone who can
// log in still can. They are matched by username.
func (s *Store) Replace(ctx context.Context, backup *zip.Reader) error {
	m, err := readManifest(backup)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var live string
		if err := tx.QueryRow(ctx, `select current_schema()`).Scan(&live); err != nil {
			return err
		}
		// Loaded beside the register first, since the backup may be from an older schema.
		loaded := "restore_" + strings.ToLower(rand.Text())
		if _, err := tx.Exec(ctx, `create schema `+loaded); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `set local search_path to `+loaded); err != nil {
			return err
		}
		if err := load(ctx, tx, backup, m); err != nil {
			return err
		}
		if err := copyTables(ctx, tx, loaded, pgx.Identifier{live}.Sanitize(), m); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `drop schema `+loaded+` cascade`)
		return err
	})
}

// copyTables replaces the register in the schema live with the one in loaded.
func copyTables(ctx context.Context, tx pgx.Tx, loaded, live string, m manifest) error {
	tables := slices.Clone(backupTables)
	if _, ok := m.Rows["inquiries"]; !ok {
		// The first backups were made without them. They must not erase customers' questions.
		tables = slices.DeleteFunc(tables, func(table string) bool { return table == "inquiries" })
	}
	// Others can read the old register until this is done, but not change it.
	if _, err := tx.Exec(ctx, `lock table `+live+`.`+strings.Join(tables, `, `+live+`.`)+` in exclusive mode`); err != nil {
		return err
	}
	for _, table := range slices.Backward(tables) {
		if table == "users" {
			continue
		}
		if _, err := tx.Exec(ctx, `delete from `+live+`.`+table); err != nil {
			return err
		}
	}
	for _, table := range tables {
		if err := copyTable(ctx, tx, loaded, live, table); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	return nil
}

func copyTable(ctx context.Context, tx pgx.Tx, loaded, live, table string) error {
	rows, err := tx.Query(ctx, `select column_name::text from information_schema.columns where table_schema = $1 and table_name = $2`, loaded, table)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var columns, values []string
	hasID := false
	for _, column := range all {
		value := `t.` + column
		switch {
		case table == "users" && (column == "id" || column == "passkey_handle"):
			continue // the account gets new ones
		case column == "id":
			hasID = true
		case column == "user_id":
			value = `(select l.id from ` + live + `.users l join ` + loaded + `.users b using (username) where b.id = t.user_id)`
		}
		columns, values = append(columns, column), append(values, value)
	}
	insert := `insert into ` + live + `.` + table + ` (` + strings.Join(columns, ", ") + `) overriding system value
		select ` + strings.Join(values, ", ") + ` from ` + loaded + `.` + table + ` t`
	if table == "users" {
		insert += ` on conflict (username) do nothing`
	}
	if _, err := tx.Exec(ctx, insert); err != nil {
		return err
	}
	if hasID {
		return continueIDs(ctx, tx, live+`.`+table)
	}
	return nil
}

// continueIDs makes new rows continue after those that were inserted with an id.
func continueIDs(ctx context.Context, tx pgx.Tx, table string) error {
	_, err := tx.Exec(ctx, `select setval(pg_get_serial_sequence('`+table+`', 'id'), (select coalesce(max(id), 0) + 1 from `+table+`), false)`)
	return err
}

func readManifest(backup *zip.Reader) (manifest, error) {
	var m manifest
	var size uint64
	for _, f := range backup.File {
		size += f.UncompressedSize64
	}
	if size > maxBackupBytes {
		return m, fmt.Errorf("%w: it is too large", ErrBadBackup)
	}
	b, err := readEntry(backup, manifestName)
	if err != nil {
		return m, fmt.Errorf("%w: %w", ErrBadBackup, err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("%w: %w", ErrBadBackup, err)
	}
	if m.Format != backupFormat || !knownMigration(m.Migration) {
		return m, ErrNewerBackup
	}
	return m, nil
}

func readEntry(backup *zip.Reader, name string) ([]byte, error) {
	file, err := backup.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file) // fails if the checksum is wrong
}

func readColumns(backup *zip.Reader, name string) ([]string, error) {
	file, err := backup.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return csv.NewReader(file).Read()
}

func restoreTable(ctx context.Context, tx pgx.Tx, backup *zip.Reader, table string, rows int64) error {
	columns, err := readColumns(backup, table+".csv")
	if err != nil {
		return err
	}
	hasID := false
	for i, column := range columns {
		hasID = hasID || column == "id"
		columns[i] = pgx.Identifier{column}.Sanitize()
	}
	// Not read into memory first, since the pictures can be large together.
	file, err := backup.Open(table + ".csv")
	if err != nil {
		return err
	}
	defer file.Close()
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, file, // fails if the checksum is wrong
		`copy `+table+` (`+strings.Join(columns, ", ")+`) from stdin with (format csv, header)`)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != rows {
		return fmt.Errorf("has %d rows, but the backup should have %d", tag.RowsAffected(), rows)
	}
	if hasID {
		return continueIDs(ctx, tx, table)
	}
	return nil
}
