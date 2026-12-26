package store

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// A backup is a zip file with one CSV file per table and a manifest that says
// which version of the schema they come from.

// backupTables are listed so that a table comes after those it refers to.
var backupTables = []string{"users", "articles", "locations", "stock", "stock_movements"}

// notInBackup holds what lets people in. A lost backup must not contain it, and
// restoring an old backup must not let in a device that was shut out since.
var notInBackup = []string{"passkeys", "sessions", "one_time_tokens", "schema_migrations"}

const (
	backupFormat = 1
	manifestName = "manifest.json"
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
				return fmt.Errorf("%s: %w", table, err)
			}
		}
		return migrate(ctx, tx, "")
	})
}

func readManifest(backup *zip.Reader) (manifest, error) {
	var m manifest
	b, err := readEntry(backup, manifestName)
	if err != nil {
		return m, fmt.Errorf("not a backup of the register: %w", err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("not a backup of the register: %w", err)
	}
	if m.Format != backupFormat || !knownMigration(m.Migration) {
		return m, errors.New("the backup is from a newer version of this program")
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

func restoreTable(ctx context.Context, tx pgx.Tx, backup *zip.Reader, table string, rows int64) error {
	b, err := readEntry(backup, table+".csv")
	if err != nil {
		return err
	}
	columns, err := csv.NewReader(bytes.NewReader(b)).Read()
	if err != nil {
		return err
	}
	hasID := false
	for i, column := range columns {
		hasID = hasID || column == "id"
		columns[i] = pgx.Identifier{column}.Sanitize()
	}
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, bytes.NewReader(b),
		`copy `+table+` (`+strings.Join(columns, ", ")+`) from stdin with (format csv, header)`)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != rows {
		return fmt.Errorf("has %d rows, but the backup should have %d", tag.RowsAffected(), rows)
	}
	if hasID {
		// New rows continue after the restored ones.
		_, err = tx.Exec(ctx, `select setval(pg_get_serial_sequence('`+table+`', 'id'), (select coalesce(max(id), 0) + 1 from `+table+`), false)`)
	}
	return err
}
