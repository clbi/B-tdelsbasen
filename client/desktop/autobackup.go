package desktop

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"
)

// How long to wait after an automatic backup that failed.
const retryAfter = 15 * time.Minute

// AutoBackup saves a backup every day on the drives that already have one,
// until ctx is done. Other drives are left alone, since they may be there for
// something else. It looks for drives at every interval.
func (a *App) AutoBackup(ctx context.Context, interval time.Duration) {
	for {
		wait := interval
		if err := a.backupDueDrives(ctx); err != nil {
			slog.Error("automatic backup failed", "error", err)
			wait = max(interval, retryAfter)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (a *App) backupDueDrives(ctx context.Context) error {
	if server, token := a.connection(); server == nil || token == "" {
		return nil
	}
	drives, err := a.drives()
	if err != nil {
		return err
	}
	var failed error
	for _, d := range drives {
		if !due(backupsOn(d.Path), time.Now()) {
			continue
		}
		if _, err := a.saveBackup(ctx, d.Path); err != nil {
			a.noteFailure(err)
			failed = errors.Join(failed, err)
		}
	}
	return failed
}

// noteFailure keeps what the person can do something about. The rest shows up
// elsewhere, or in time as a backup that is too old.
func (a *App) noteFailure(err error) {
	var f failure
	if !errors.As(err, &f) {
		return
	}
	switch f.code {
	case "drive_full", "drive_failed", "backup_failed":
		a.mu.Lock()
		a.autoFailure = f.code
		a.mu.Unlock()
	}
}

// due says whether a drive is used for backups but has none from today.
func due(backups []time.Time, now time.Time) bool {
	today := now.Format(time.DateOnly)
	for _, t := range backups {
		if t.Format(time.DateOnly) == today {
			return false
		}
	}
	return len(backups) > 0
}

// backupsOn returns when the backups in the folder were made, by their names.
func backupsOn(dir string) []time.Time {
	entries, err := os.ReadDir(dir)
	if err != nil {
		slog.Warn("could not read a drive", "error", err)
		return nil
	}
	var times []time.Time
	for _, e := range entries {
		if t, err := time.ParseInLocation(backupName, e.Name(), time.Local); err == nil {
			times = append(times, t)
		}
	}
	return times
}

func latest(times []time.Time) time.Time {
	var last time.Time
	for _, t := range times {
		if t.After(last) {
			last = t
		}
	}
	return last
}

func (a *App) writeBackupStatus(w http.ResponseWriter) {
	last, err := a.settings.LastBackup()
	if err != nil {
		internalError(w, err)
		return
	}
	a.mu.Lock()
	code := a.autoFailure
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, struct {
		LastBackup time.Time `json:"last_backup,omitzero"`
		Failure    string    `json:"failure,omitempty"`
	}{last, code})
}
