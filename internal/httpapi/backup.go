package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

func (a *api) backup(w http.ResponseWriter, r *http.Request, u store.User) error {
	// Complete before anything is sent, so that a failure is never taken for a backup.
	var b bytes.Buffer
	if err := a.store.Backup(r.Context(), &b); err != nil {
		return err
	}
	// A slow connection may need longer than the server gives other answers.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute)); err != nil {
		return err
	}
	slog.InfoContext(r.Context(), "backup downloaded", "user", u.Username, "bytes", b.Len())
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Length", strconv.Itoa(b.Len()))
	h.Set("Cache-Control", "no-store")
	_, _ = b.WriteTo(w) // can only fail if the caller has gone
	return nil
}
