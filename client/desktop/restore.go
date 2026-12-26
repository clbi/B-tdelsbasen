package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type savedBackup struct {
	File    string    `json:"file"`
	SavedAt time.Time `json:"saved_at"`
}

// listBackups answers with the backups on a drive, the latest first.
func (a *App) listBackups(w http.ResponseWriter, r *http.Request) {
	drive, err := a.pluggedIn(r.URL.Query().Get("path"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	times := backupsOn(drive.Path)
	slices.SortFunc(times, func(x, y time.Time) int { return y.Compare(x) })
	backups := []savedBackup{}
	for _, t := range times {
		backups = append(backups, savedBackup{t.Format(backupName), t})
	}
	writeJSON(w, http.StatusOK, backups)
}

// restore replaces the register with a backup on a drive. The register as it
// is now is saved on the drive first, so that the restore can be undone.
func (a *App) restore(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	content, err := a.readBackup(in.Path, in.File)
	if err != nil {
		writeFailure(w, err)
		return
	}
	undo, err := a.saveBackup(r.Context(), in.Path)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if err := a.sendBackup(r.Context(), content); err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"undo_file": undo})
}

func (a *App) readBackup(path, file string) ([]byte, error) {
	drive, err := a.pluggedIn(path)
	if err != nil {
		return nil, err
	}
	// Only names that a backup can have, so never a file in another folder.
	if _, err := time.Parse(backupName, file); err != nil {
		return nil, failure{http.StatusBadRequest, "bad_request", err}
	}
	content, err := os.ReadFile(filepath.Join(drive.Path, file))
	if err != nil {
		return nil, failure{http.StatusConflict, "backup_unreadable", err}
	}
	if err := checkArchive(content); err != nil {
		return nil, failure{http.StatusConflict, "bad_backup", err}
	}
	return content, nil
}

func (a *App) sendBackup(ctx context.Context, content []byte) error {
	server, token := a.connection()
	if server == nil {
		return failure{http.StatusServiceUnavailable, "no_server", errors.New("choose a server first")}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", server.String()+"/api/restore", bytes.NewReader(content))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/zip")
	res, err := backupClient.Do(req)
	if err != nil {
		// The server may have finished even though the answer was lost.
		return failure{http.StatusBadGateway, "restore_unknown", err}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent {
		return nil
	}
	var answer struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	_ = json.Unmarshal(body, &answer)
	switch answer.Code {
	case "bad_backup", "newer_backup", "not_logged_in":
		return failure{res.StatusCode, answer.Code, errors.New(answer.Message)}
	}
	if res.StatusCode >= 502 && res.StatusCode <= 504 {
		// From a proxy, which does not know what the server went on to do.
		return failure{http.StatusBadGateway, "restore_unknown", errors.New(res.Status)}
	}
	return failure{http.StatusBadGateway, "restore_failed", errors.New("the server answered " + res.Status)}
}
