package httpapi

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

func (a *api) backup(w http.ResponseWriter, r *http.Request, u store.User) error {
	// Complete before anything is sent, so that a failure is never taken for a backup.
	var b bytes.Buffer
	if err := a.store.Backup(r.Context(), &b); err != nil {
		return err
	}
	slog.InfoContext(r.Context(), "backup downloaded", "user", u.Username, "bytes", b.Len())
	return writeFile(w, "application/zip", &b)
}

const maxBackupUpload = 200 << 20

// restore replaces the register with the backup in the body.
func (a *api) restore(w http.ResponseWriter, r *http.Request, u store.User) error {
	if err := allowSlow(w); err != nil {
		return err
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBackupUpload))
	if err != nil {
		return badRequest{"could not read the backup: " + err.Error()}
	}
	backup, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("%w: %w", store.ErrBadBackup, err)
	}
	if err := a.store.Replace(r.Context(), backup); err != nil {
		return err
	}
	slog.WarnContext(r.Context(), "register replaced with a backup", "user", u.Username, "bytes", len(b))
	w.WriteHeader(http.StatusNoContent)
	return nil
}
