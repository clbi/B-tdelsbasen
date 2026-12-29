package desktop

import (
	"context"
	"log/slog"
	"net/http"
)

// Updates is what the user interface needs to know about new versions.
type Updates interface {
	// Status returns the version that waits to be installed, if any, and what
	// the program does about updates while it starts: "checking",
	// "downloading", or nothing when that is over.
	Status() (ready, starting string)
	// Restart closes the program and opens the new version.
	Restart(ctx context.Context) error
}

func (a *App) writeUpdateStatus(w http.ResponseWriter) {
	var ready, starting string
	if a.Updates != nil {
		ready, starting = a.Updates.Status()
	}
	writeJSON(w, http.StatusOK, map[string]string{"ready": ready, "starting": starting})
}

func (a *App) restartToUpdate(w http.ResponseWriter) {
	var ready string
	if a.Updates != nil {
		ready, _ = a.Updates.Status()
	}
	if ready == "" {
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
