package desktop

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
)

const keyringService = "Båtdelsbasen"

// UserSettings keeps the server address and the time of the last backup in a file in Dir and the session token
// in the operating system's keychain, which is Credential Manager on Windows.
type UserSettings struct{ Dir string }

type settingsFile struct {
	Server     string    `json:"server"`
	LastBackup time.Time `json:"last_backup,omitzero"`
}

func (s UserSettings) path() string { return filepath.Join(s.Dir, "settings.json") }

// read returns an empty file if there is none, or if it is damaged.
func (s UserSettings) read() (settingsFile, error) {
	b, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return settingsFile{}, nil
	} else if err != nil {
		return settingsFile{}, err
	}
	var file settingsFile
	if err := json.Unmarshal(b, &file); err != nil {
		return settingsFile{}, nil
	}
	return file, nil
}

var updating sync.Mutex

func (s UserSettings) update(change func(*settingsFile)) error {
	updating.Lock()
	defer updating.Unlock()
	file, err := s.read()
	if err != nil {
		return err
	}
	change(&file)
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(file)
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(), b, 0o600)
}

func (s UserSettings) Load() (server, token string, err error) {
	file, err := s.read()
	if err != nil || file.Server == "" {
		return "", "", err
	}
	token, err = keyring.Get(keyringService, "session")
	if errors.Is(err, keyring.ErrNotFound) {
		err = nil
	}
	return file.Server, token, err
}

func (s UserSettings) SaveServer(server string) error {
	return s.update(func(f *settingsFile) { f.Server = server })
}

func (s UserSettings) LastBackup() (time.Time, error) {
	file, err := s.read()
	return file.LastBackup, err
}

func (s UserSettings) SaveLastBackup(t time.Time) error {
	return s.update(func(f *settingsFile) { f.LastBackup = t })
}

func (s UserSettings) SaveToken(token string) error {
	if token != "" {
		return keyring.Set(keyringService, "session", token)
	}
	if err := keyring.Delete(keyringService, "session"); !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
