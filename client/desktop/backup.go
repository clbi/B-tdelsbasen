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
	"time"
)

// Drive is a USB drive to save backups on.
type Drive struct {
	Path string `json:"path"`
	Name string `json:"name"` // may be empty
	Free uint64 `json:"free"` // bytes
}

var backupClient = &http.Client{Timeout: 10 * time.Minute}

func (a *App) listDrives(w http.ResponseWriter) {
	drives, err := a.drives()
	if err != nil {
		internalError(w, err)
		return
	}
	if drives == nil {
		drives = []Drive{}
	}
	writeJSON(w, http.StatusOK, drives)
}

// backup saves a copy of the register on the drive and answers only when the
// copy has been read back.
func (a *App) backup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	server, token := a.connection()
	if server == nil {
		writeError(w, http.StatusServiceUnavailable, "no_server", "choose a server first")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", server.String()+"/api/backup", nil)
	if err != nil {
		internalError(w, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := backupClient.Do(req)
	if err != nil {
		unreachable(w, r, err)
		return
	}
	defer res.Body.Close()
	content, err := io.ReadAll(res.Body)
	if err != nil {
		unreachable(w, r, err)
		return
	}
	if res.StatusCode == http.StatusUnauthorized {
		writeError(w, res.StatusCode, "not_logged_in", "log in first")
		return
	}
	if res.StatusCode != http.StatusOK {
		writeError(w, http.StatusBadGateway, "backup_failed", "the server answered "+res.Status)
		return
	}
	if err := checkArchive(content); err != nil {
		slog.Error("the server sent a damaged backup", "error", err)
		writeError(w, http.StatusBadGateway, "backup_failed", "the server sent a damaged backup")
		return
	}

	// Looked up now, since the drive may have been unplugged during the download.
	drives, err := a.drives()
	if err != nil {
		internalError(w, err)
		return
	}
	i := slices.IndexFunc(drives, func(d Drive) bool { return d.Path == in.Path })
	if i < 0 {
		writeError(w, http.StatusConflict, "drive_missing", "the drive is not plugged in")
		return
	}
	if drives[i].Free < uint64(len(content)) {
		writeError(w, http.StatusConflict, "drive_full", "there is not enough room on the drive")
		return
	}
	name := "Batdelsbasen " + time.Now().Format("2006-01-02 15.04.05") + ".zip"
	if err := saveVerified(r.Context(), filepath.Join(in.Path, name), content); err != nil {
		slog.Error("could not save the backup", "error", err)
		writeError(w, http.StatusConflict, "drive_failed", "the backup could not be saved on the drive")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"file": name})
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
	partial := path + ".part"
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
