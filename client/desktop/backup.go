package desktop

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Drive is a USB drive to save backups on.
type Drive struct {
	Path string `json:"path"`
	Name string `json:"name"` // may be empty
	Free uint64 `json:"free"` // bytes
}

// backupName is the layout of a backup's file name, in local time.
const backupName = "Batdelsbasen 2006-01-02 15.04.05.zip"

var backupClient = &http.Client{Timeout: 10 * time.Minute}

func (a *App) listDrives(w http.ResponseWriter) {
	drives, err := a.drives()
	if err != nil {
		internalError(w, err)
		return
	}
	type listed struct {
		Drive
		LastBackup time.Time `json:"last_backup,omitzero"`
	}
	all := []listed{}
	for _, d := range drives {
		all = append(all, listed{d, latest(backupsOn(d.Path))})
	}
	writeJSON(w, http.StatusOK, all)
}

func (a *App) backup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	name, err := a.saveBackup(r.Context(), in.Path)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"file": name})
}

// failure is an error with a code that the user interface can explain.
type failure struct {
	status int
	code   string
	err    error
}

func (f failure) Error() string { return f.code + ": " + f.err.Error() }

func writeFailure(w http.ResponseWriter, err error) {
	slog.Error("backup or restore failed", "error", err)
	f := failure{http.StatusInternalServerError, "internal", err}
	errors.As(err, &f)
	writeError(w, f.status, f.code, f.err.Error())
}

// pluggedIn finds the drive among those that are plugged in now.
func (a *App) pluggedIn(path string) (Drive, error) {
	drives, err := a.drives()
	if err != nil {
		return Drive{}, err
	}
	i := slices.IndexFunc(drives, func(d Drive) bool { return d.Path == path })
	if i < 0 {
		return Drive{}, failure{http.StatusConflict, "drive_missing", errors.New("the drive is not plugged in")}
	}
	return drives[i], nil
}

// saveBackup saves a copy of the register on the drive. When it returns, the
// copy has been read back.
func (a *App) saveBackup(ctx context.Context, path string) (name string, err error) {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	content, err := a.fetchBackup(ctx)
	if err != nil {
		return "", err
	}
	// Looked up now, since the drive may have been unplugged during the download.
	drive, err := a.pluggedIn(path)
	if err != nil {
		return "", err
	}
	if drive.Free < uint64(len(content)) {
		return "", failure{http.StatusConflict, "drive_full", errors.New("there is not enough room on the drive")}
	}
	now := time.Now()
	name = freeName(path, now)
	if err := saveVerified(ctx, filepath.Join(path, name), content); err != nil {
		return "", failure{http.StatusConflict, "drive_failed", err}
	}
	a.mu.Lock()
	a.autoFailure = ""
	a.mu.Unlock()
	if err := a.settings.SaveLastBackup(now); err != nil {
		slog.Warn("could not remember the time of the backup", "error", err)
	}
	return name, nil
}

// freeName returns a name for a backup made now. A backup from the same second
// must not be overwritten, so the name may be a little later.
func freeName(dir string, now time.Time) string {
	for ; ; now = now.Add(time.Second) {
		name := now.Format(backupName)
		if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			return name // if the drive can't be read, saving fails too
		}
	}
}

func (a *App) fetchBackup(ctx context.Context) ([]byte, error) {
	server, token := a.connection()
	if server == nil {
		return nil, failure{http.StatusServiceUnavailable, "no_server", errors.New("choose a server first")}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", server.String()+"/api/backup", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := backupClient.Do(req)
	if err != nil {
		return nil, failure{http.StatusBadGateway, "unreachable", err}
	}
	defer res.Body.Close()
	content, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, failure{http.StatusBadGateway, "unreachable", err}
	}
	if res.StatusCode == http.StatusUnauthorized {
		return nil, failure{res.StatusCode, "not_logged_in", errors.New("log in first")}
	}
	if res.StatusCode != http.StatusOK {
		return nil, failure{http.StatusBadGateway, "backup_failed", errors.New("the server answered " + res.Status)}
	}
	if err := checkArchive(content); err != nil {
		return nil, failure{http.StatusBadGateway, "backup_failed", err}
	}
	return content, nil
}

// checkArchive reads every file in the archive, which compares their checksums.
func checkArchive(content []byte) error {
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return err
	}
	if len(archive.File) == 0 {
		return errors.New("the archive is empty")
	}
	for _, f := range archive.File {
		file, err := f.Open()
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		_, err = io.Copy(io.Discard, file)
		file.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

// saveVerified leaves either a complete file or none. The content is on the
// drive when it returns, so the drive can be unplugged.
func saveVerified(ctx context.Context, path string, content []byte) (err error) {
	removePartials(filepath.Dir(path))
	partial := path + partialSuffix
	defer func() {
		if err != nil {
			os.Remove(partial)
		}
	}()
	if err := writeAndSync(partial, content); err != nil {
		return err
	}
	saved, err := os.ReadFile(partial)
	if err != nil {
		return err
	}
	if !bytes.Equal(saved, content) {
		return errors.New("the file on the drive differs from what was written")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(partial, path)
}

func writeAndSync(path string, content []byte) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(content); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	return file.Close()
}

const partialSuffix = ".part"

// removePartials removes what is left of backups that were interrupted.
func removePartials(dir string) {
	entries, _ := os.ReadDir(dir) // if it can't be read, saving fails too
	for _, e := range entries {
		name, partial := strings.CutSuffix(e.Name(), partialSuffix)
		if _, err := time.Parse(backupName, name); partial && err == nil {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
