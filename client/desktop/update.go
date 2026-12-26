package desktop

import (
	"context"
	"log/slog"
	"net/http"
)

// Updates is what the user interface needs to know about new versions.
type Updates interface {
	// Ready returns the version that waits to be installed, or an empty string.
	Ready() string
	// Restart closes the program and opens the new version.
	Restart(ctx context.Context) error
}

func (a *App) writeUpdateStatus(w http.ResponseWriter) {
	var ready string
	if a.Updates != nil {
		ready = a.Updates.Ready()
	}
	writeJSON(w, http.StatusOK, map[string]string{"ready": ready})
}

func (a *App) restartToUpdate(w http.ResponseWriter) {
	if a.Updates == nil || a.Updates.Ready() == "" {
		writeError(w, http.StatusConflict, "no_update", "there is no new version to install")
		return
	}
	// Not the request's context, which ends when the window closes.
	if err := a.Updates.Restart(context.Background()); err != nil {
		slog.Error("could not restart to update", "error", err)
		writeError(w, http.StatusInternalServerError, "update_failed", "the new version could not be started")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
