package httpapi

import (
	"bytes"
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
